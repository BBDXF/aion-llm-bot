// Package aionevents is the Aion side of the gateway's event intake: the
// game server's BotEventBridge (see the aion-server-playerbots fork) posts
// JSON events here with a plain HTTP POST instead of holding a WebSocket
// like mod-llm-bridge does. Each post carries a bot's profile (the server
// sends it with every event), a method (bot.event.player_chat or
// bot.event.ambient) and the event's own fields; the gateway answers with
// the line the bot should say, or 204 when it has nothing to say.
//
// The response is what the game server picks up on the bot's next chat
// review (BotEventBridge.answerFor), so the answer names the bot and the
// channel it belongs in:
//
//	{"bot":"<name>","channel":"region|trade|group|shout|whisper","to":"<player>","text":"<line>"}
package aionevents

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/BBDXF/aion-llm-bot/gateway/internal/agent"
	"github.com/BBDXF/aion-llm-bot/gateway/internal/bridge"
)

// Event is the body of one POST. The game server's profile() map is sent at
// the top level (name, level, class, race, faction, gender, worldId, place,
// x, y, z, hp, maxHp, mp, maxMp, kinah, dead, role, gear, party) plus:
//
//	method   "bot.event.player_chat" | "bot.event.ambient" | "bot.event.reply"
//	from     speaker name (player_chat)
//	channel  "say" | "shout" | "whisper" | "region" | "trade" | "reaction" | "group"
//	text     what was said (player_chat)
//	to       bot name when a player whispered it (player_chat)
//	situation "region" | "trade" | "reaction" | "group" | "levelup" (ambient)
//	pool     the pool line the server is about to say (ambient: what to improve on)
type Event struct {
	Method string `json:"method"`

	// Bot profile (the same flat map the server sends).
	Name    string  `json:"name"`
	Level   int     `json:"level"`
	Class   string  `json:"class"` // PlayerClass enum name, e.g. "TEMPLAR"
	Race    string  `json:"race"`  // "ELYOS" | "ASMODIANS" | "PC_ALL"
	Faction string  `json:"faction"`
	Gender  string  `json:"gender"`
	WorldID int     `json:"worldId"`
	Place   string  `json:"place"`
	X       float64 `json:"x"`
	Y       float64 `json:"y"`
	Z       float64 `json:"z"`
	HP      int     `json:"hp"`
	MaxHP   int     `json:"maxHp"`
	MP      int     `json:"mp"`
	MaxMP   int     `json:"maxMp"`
	Kinah   int64   `json:"kinah"`
	Dead    bool    `json:"dead"`
	Role    string  `json:"role"`
	Gear    string  `json:"gear"`
	Party   string  `json:"party"`

	// player_chat
	From    string `json:"from"`
	Channel string `json:"channel"`
	Text    string `json:"text"`
	To      string `json:"to"`

	// ambient / reply
	Situation string `json:"situation"`
	Pool      string `json:"pool"`
}

// classIDs maps the server's PlayerClass enum names to Aion's client class
// ids, so the agent's persona table (keyed by id) can work on them.
var classIDs = map[string]int{
	"WARRIOR": 0, "GLADIATOR": 1, "TEMPLAR": 2,
	"SCOUT": 3, "ASSASSIN": 4, "RANGER": 5,
	"MAGE": 6, "SORCERER": 7, "SPIRIT_MASTER": 8,
	"PRIEST": 9, "CLERIC": 10, "CHANTER": 11,
	"ENGINEER": 12, "RIDER": 13, "GUNNER": 14, "ARTIST": 15, "BARD": 16,
}

// raceIDs maps the server's Race enum names to the persona table's ids:
// 0 Elyos, 1 Asmodian. PC_ALL (not a real character) is treated as Elyos.
func raceIDs(name string) int {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "ASMODIANS", "ASMODIAN":
		return 1
	default:
		return 0
	}
}

func genderID(name string) int {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "female":
		return 1
	default:
		return 0
	}
}

// Handler serves POST {path} for the game server. It implements
// http.Handler and registerJSONRPC for the bot.query.* requests the agent
// sends over the bridge (which the Aion server does not speak), answering
// them from the last profile seen for that name.
type Handler struct {
	Agent *agent.Agent

	mu       sync.RWMutex
	profiles map[string]*agent.Profile
	states   map[string]*agent.State
	lastAt   map[string]time.Time
}

func New() *Handler {
	return &Handler{
		profiles: map[string]*agent.Profile{},
		states:   map[string]*agent.State{},
		lastAt:   map[string]time.Time{},
	}
}

// Register installs the bot.query.profile / bot.query.state request handlers
// the agent calls through the bridge. The Aion server sends profiles inline
// with each event instead of serving them over WebSocket, so the gateway
// answers from what it was last told.
func (h *Handler) Register(b *bridge.Server) {
	b.RegisterRequestHandler("bot.query.profile", func(params json.RawMessage) (any, error) {
		var p struct {
			BotGuid uint32 `json:"botGuid"`
			Name    string `json:"name"`
		}
		_ = json.Unmarshal(params, &p)
		h.mu.RLock()
		defer h.mu.RUnlock()
		if prof := h.byNameLocked(p.Name); prof != nil {
			return prof, nil
		}
		return nil, errors.New("no profile known for this bot until it sends an event")
	})
	b.RegisterRequestHandler("bot.query.state", func(params json.RawMessage) (any, error) {
		var p struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(params, &p)
		h.mu.RLock()
		defer h.mu.RUnlock()
		for name, st := range h.states {
			if p.Name == "" || strings.EqualFold(name, p.Name) {
				return st, nil
			}
		}
		return nil, errors.New("no state known for this bot until it sends an event")
	})
	b.RegisterRequestHandler("bot.list_active", func(params json.RawMessage) (any, error) {
		h.mu.RLock()
		defer h.mu.RUnlock()
		out := make([]*agent.Profile, 0, len(h.profiles))
		for _, p := range h.profiles {
			out = append(out, p)
		}
		return out, nil
	})
}

func (h *Handler) byNameLocked(name string) *agent.Profile {
	if name == "" {
		return nil
	}
	for n, p := range h.profiles {
		if strings.EqualFold(n, name) {
			return p
		}
	}
	return nil
}

// ServeHTTP takes one event and answers with the line the bot should say.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if h.Agent == nil {
		http.Error(w, "agent not configured", http.StatusServiceUnavailable)
		return
	}
	var ev Event
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&ev); err != nil {
		http.Error(w, "invalid JSON: "+err.Error(), http.StatusBadRequest)
		return
	}
	if ev.Name == "" {
		http.Error(w, "name is required", http.StatusBadRequest)
		return
	}
	h.remember(&ev)

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	switch ev.Method {
	case "bot.event.player_chat":
		line := h.handlePlayerChat(ctx, &ev)
		if line == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.writeSay(w, sayOf(&ev, line))
	case "bot.event.ambient":
		line := h.handleAmbient(ctx, &ev)
		if line == "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.writeSay(w, sayOf(&ev, line))
	default:
		http.Error(w, "unknown method: "+ev.Method, http.StatusBadRequest)
	}
}

// remember stores the profile carried by the event so the agent's
// bot.query.profile/state calls (made over the bridge) can be answered.
func (h *Handler) remember(ev *Event) {
	prof := &agent.Profile{
		Name:     ev.Name,
		Class:    classIDs[strings.ToUpper(ev.Class)],
		Race:     raceIDs(ev.Race),
		Gender:   genderID(ev.Gender),
		Level:    ev.Level,
		IsTank:   ev.Role == "tank",
		IsHealer: ev.Role == "healer",
		IsDps:    ev.Role == "dps",
	}
	st := &agent.State{
		Level:     ev.Level,
		Health:    ev.HP,
		MaxHealth: ev.MaxHP,
		ZoneID:    ev.WorldID,
	}
	for _, name := range splitList(ev.Gear) {
		st.Equipped = append(st.Equipped, agent.ItemInfo{Name: name})
	}
	for _, name := range splitList(ev.Party) {
		st.Members = append(st.Members, agent.MemberInfo{Name: name})
	}
	h.mu.Lock()
	h.profiles[ev.Name] = prof
	h.states[ev.Name] = st
	h.lastAt[ev.Name] = time.Now()
	h.mu.Unlock()
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// handlePlayerChat runs the chat path the same way the WebSocket
// bot.event.chat notification does, and returns the reply line ("" = none).
func (h *Handler) handlePlayerChat(ctx context.Context, ev *Event) string {
	channel := "whisper"
	if ev.Channel == "shout" {
		channel = "say"
	} else if ev.Channel == "region" || ev.Channel == "trade" || ev.Channel == "group" {
		channel = ev.Channel
	}
	// Only a whisper addressed to this bot, a region shout a bot may answer,
	// or a whisper mention gets an answer; conversations between other
	// players are not something a bot butts into.
	if ev.Channel == "say" || ev.Channel == "region" {
		// ordinary talk near bots: only answer when the bot is named
		if !strings.Contains(strings.ToLower(ev.Text), strings.ToLower(ev.Name)) {
			return ""
		}
	}
	reply, err := h.Agent.ReplyToChat(ctx, ev.Name, ev.From, ev.Text, channel)
	if err != nil {
		log.Printf("aionevents: chat %s -> %s: %v", ev.From, ev.Name, err)
		return ""
	}
	return reply
}

// handleAmbient runs the ambient path: the bot is about to say a line from
// its pool (region/trade/reaction) and the model is asked to improve on it,
// or an event (death/kill/levelup) the bot could remark on.
func (h *Handler) handleAmbient(ctx context.Context, ev *Event) string {
	situation := ev.Situation
	if situation == "" {
		situation = "region"
	}
	reply, err := h.Agent.ReplyToAmbient(ctx, ev.Name, situation, ev.Pool)
	if err != nil {
		log.Printf("aionevents: ambient %s (%s): %v", ev.Name, situation, err)
		return ""
	}
	return reply
}

type sayBody struct {
	Bot     string `json:"bot"`
	Channel string `json:"channel"`
	To      string `json:"to,omitempty"`
	Text    string `json:"text"`
}

// sayOf fills the answer for the event: the channel is the one the line
// belongs to. A whisper's answer goes back to the whisperer; a local say
// stays local (the server sends it as a shout to the players around);
// a region, trade or reaction line goes out in the channel the pool line
// was for; a reaction is a Region line.
func sayOf(ev *Event, line string) sayBody {
	say := sayBody{Bot: ev.Name, Channel: "region", Text: line}
	switch ev.Method {
	case "bot.event.player_chat":
		switch ev.Channel {
		case "whisper":
			say.Channel = "whisper"
			say.To = ev.From
		case "shout":
			say.Channel = "shout"
		case "say":
			// the server reads "shout" for a line spoken where the player
			// stood; a "say" answer is said in the same local channel
			say.Channel = "shout"
		default:
			say.Channel = ev.Channel
		}
	case "bot.event.ambient":
		switch ev.Situation {
		case "trade":
			say.Channel = "trade"
		case "group":
			say.Channel = "group"
		default:
			say.Channel = "region"
		}
	}
	return say
}

func (h *Handler) writeSay(w http.ResponseWriter, say sayBody) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(say)
}
