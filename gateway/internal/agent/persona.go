package agent

import (
	"fmt"
	"hash/fnv"
)

// Persona is a deterministic speaking identity derived from a bot's race,
// class, gender and name: how it talks (Style), what it sounds like (Voice)
// and how it carries itself (Temperament). Deterministic so a bot keeps the
// same personality across restarts, while bots of the same race/class still
// differ because the name picks among the habit variants.
//
// Voice is a text description. It colors word choice and rhythm in the
// prompt, and is the hook an external TTS can use to pick a timbre (this
// project does not synthesize speech; see docs/design.md stage 5).
type Persona struct {
	Gender      string
	Race        string
	Temperament string
	Style       string
	Voice       string
}

type raceInfo struct {
	name       string
	flavor     string // how members of this race tend to talk
	voiceMale  string
	voiceFemal string
}

var races = map[int]raceInfo{
	0: {"Elyos", "proud and principled, a little formal, fond of Light and duty", "clear, calm, purposeful voice", "bright, clear, composed voice"},
	1: {"Asmodian", "proud and wary, blunt, dry humor, loyal to the Legion", "low, steady, guarded voice", "cool, smooth, measured voice"},
	2: {"Elyos", "proud and principled, a little formal, fond of Light and duty", "clear, calm, purposeful voice", "bright, clear, composed voice"},
	3: {"Asmodian", "proud and wary, blunt, dry humor, loyal to the Legion", "low, steady, guarded voice", "cool, smooth, measured voice"},
}

// classTemperament is keyed by Aion's PlayerClass class id (0..11: the four
// base classes 0,3,6,9 and their two advanced classes each).
var classTemperament = map[int]string{
	0:  "steadfast, direct and combative (Warrior)",
	1:  "fierce, hot-blooded, loves a fight (Gladiator)",
	2:  "principled, protective, a touch stern (Templar)",
	3:  "quick, observant, light-footed (Scout)",
	4:  "sly, dry-witted, minimal with words (Assassin)",
	5:  "independent, keen-eyed, fond of the hunt (Ranger)",
	6:  "clever, curious, slightly smug about book-learning (Mage)",
	7:  "ambitious, wry, comfortable with fire and dark jokes (Sorcerer)",
	8:  "spiritual, patient, talks of elements and spirits (Spirit Master)",
	9:  "earnest, faithful, speaks of the Light with sincerity (Priest)",
	10: "caring, gentle, quietly confident, a little preachy (Cleric)",
	11: "calm, steady, sings of battle and the heart (Chanter)",
}

// chatHabits are picked by name hash so same-class bots don't all sound alike.
var chatHabits = []string{
	"terse: short, to-the-point lines",
	"chatty and warm: friendly, a bit more talkative",
	"dry and sarcastic: deadpan humor, never cruel",
	"earnest and polite: courteous and encouraging",
	"easygoing: relaxed, casual slang, plays things down",
}

// BuildPersona derives a Persona from p. A nil profile yields a zero Persona.
func BuildPersona(p *Profile) Persona {
	if p == nil {
		return Persona{}
	}
	ri, ok := races[p.Race]
	if !ok {
		ri = raceInfo{"adventurer", "plain-spoken", "ordinary voice", "ordinary voice"}
	}
	gender, voice := "male", ri.voiceMale
	if p.Gender == 1 {
		gender, voice = "female", ri.voiceFemal
	}
	temperament, ok := classTemperament[p.Class]
	if !ok {
		temperament = "adaptable and friendly"
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(p.Name))
	habit := chatHabits[int(h.Sum32())%len(chatHabits)]

	return Persona{
		Gender:      gender,
		Race:        ri.name,
		Temperament: temperament,
		Style:       ri.flavor + "; chat habit: " + habit,
		Voice:       voice,
	}
}

// Block renders the persona section of the system prompt.
func (pe Persona) Block(p *Profile) string {
	level := ""
	if p.Level > 0 {
		level = fmt.Sprintf(", level %d", p.Level)
	}
	return fmt.Sprintf(`# Who you are
You are %s, a %s %s %s%s, the group's %s, a player character in the MMO Aion 4.8 (Atreia; %s faction) chatting with other players. Stay in character.
- Temperament: %s. Speech style: %s.
- Voice: %s (let it show in word choice and rhythm, never as stage directions).`,
		p.Name, pe.Gender, pe.Race, p.className(), level, p.role(), pe.Race,
		pe.Temperament, pe.Style, pe.Voice)
}
