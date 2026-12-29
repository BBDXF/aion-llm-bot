package com.aionemu.gameserver.playerbot;

import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.LinkedBlockingDeque;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import com.aionemu.gameserver.configs.main.PlayerBotConfig;
import com.aionemu.gameserver.model.Race;
import com.aionemu.gameserver.model.gameobjects.Item;
import com.aionemu.gameserver.model.gameobjects.player.Player;
import com.aionemu.gameserver.model.team.TeamMember;
import com.aionemu.gameserver.playerbot.social.BotChat;
import com.aionemu.gameserver.playerbot.social.BotRole;

/**
 * The game server's side of the LLM gateway: a few events (a player spoke, a bot is about to say something on its own) are put on a small bounded
 * queue, posted to the gateway as JSON, and the gateway's answer is what the bot says instead of a line from the phrase pools
 * ({@code bot_chat/chat_<language>.txt}).
 * <p>
 * Nothing here runs in a game tick: {@link #playerChat} and {@link #ask} only offer an event to the queue and return; one virtual thread drains
 * the queue and posts with the JDK {@link HttpClient} under a timeout. Every answer is tied to its bot by name, and kept until a chat review on
 * that bot's map picks it up ({@link #answerFor}) — so a slow or missing gateway delays nothing and the pool line goes out instead.
 * <p>
 * The gateway is optional. With {@code gameserver.playerbot.llm.enable = false} (the default) this class does nothing at all.
 * <p>
 * Wire format: one HTTP POST per event, {@code {"method":"bot.event.<name>","params":{...}}}. The gateway answers {@code 200 application/json}
 * <pre>{"bot":"&lt;name&gt;","channel":"region|trade|group|shout|whisper","to":"&lt;player name&gt;","text":"&lt;line&gt;"}</pre>
 * or {@code 204} for nothing to say; anything else is logged and dropped.
 */
public final class BotEventBridge {

	private static final Logger log = LoggerFactory.getLogger(BotEventBridge.class);

	/** Past this the oldest event is dropped: a slow gateway must not grow a queue for a busy server. */
	private static final int QUEUE_CAPACITY = 256;
	/** How long an unused answer is kept before it is thrown away. */
	private static final long ANSWER_TTL_MILLIS = 20_000;

	/**
	 * A line the gateway wrote for one bot.
	 *
	 * @param bot     The bot that says it.
	 * @param channel {@code region}, {@code trade}, {@code group}, {@code shout} or {@code whisper}.
	 * @param to      For a whisper, the player it goes to; null otherwise.
	 * @param text    The line (plain text, no markup).
	 */
	public record Answer(String bot, String channel, String to, String text, long at) {
	}

	private static final LinkedBlockingDeque<Map<String, Object>> QUEUE = new LinkedBlockingDeque<>(QUEUE_CAPACITY);
	/** Latest unused answer per bot name. */
	private static final Map<String, Answer> ANSWERS = new ConcurrentHashMap<>();
	private static volatile HttpClient client;
	private static volatile String baseUrl = "";
	private static volatile String token = "";
	private static volatile long timeoutMillis = 3000;
	private static boolean started;

	private BotEventBridge() {
	}

	/** Starts the drain thread. Called once, from {@link PlayerBotService}; a no-op when disabled. */
	public static synchronized void start() {
		if (started || !PlayerBotConfig.LLM_ENABLE)
			return;
		baseUrl = trimUrl(PlayerBotConfig.LLM_URL);
		if (baseUrl.isEmpty()) {
			log.warn("LLM bridge: gameserver.playerbot.llm.enable is true but gameserver.playerbot.llm.url is empty, so the bridge stays off");
			return;
		}
		token = PlayerBotConfig.LLM_TOKEN == null ? "" : PlayerBotConfig.LLM_TOKEN.strip();
		timeoutMillis = PlayerBotConfig.LLM_TIMEOUT_MS > 0 ? PlayerBotConfig.LLM_TIMEOUT_MS : 3000;
		client = HttpClient.newBuilder().connectTimeout(Duration.ofMillis(timeoutMillis)).version(HttpClient.Version.HTTP_1_1).build();
		started = true;
		Thread.ofVirtual().name("playerbot-llm-bridge").start(BotEventBridge::drain);
		log.info("LLM bridge: posting bot events to {}", baseUrl);
	}

	/** @return true when the bridge is on and has a URL to post to. */
	public static boolean isEnabled() {
		return started && client != null;
	}

	/**
	 * A player spoke in a channel bots can read.
	 *
	 * @param speaker The player.
	 * @param channel {@code say}, {@code shout} or {@code whisper}.
	 * @param to      The character whispered, or null.
	 * @param text    What was said.
	 */
	public static void playerChat(Player speaker, String channel, Player to, String text) {
		if (!isEnabled() || speaker == null || speaker.isBot() || text == null || text.isBlank())
			return;
		Map<String, Object> params = new HashMap<>();
		params.put("from", speaker.getName());
		params.put("channel", channel);
		params.put("text", text);
		params.put("worldId", speaker.getWorldId());
		params.put("race", speaker.getRace().name());
		params.put("x", speaker.getX());
		params.put("y", speaker.getY());
		params.put("z", speaker.getZ());
		if (to != null && to.isBot())
			params.put("to", to.getName());
		offer("bot.event.player_chat", params);
	}

	/**
	 * A bot is about to say a line from its phrase pool: asks the gateway to write it instead. This does not wait — the gateway's answer is picked
	 * up by a later review ({@link #answerFor}), and until then the pool line is what the bot says.
	 *
	 * @param bot       The bot.
	 * @param situation {@code region}, {@code trade}, {@code reaction} or {@code group}.
	 * @param poolLine  The line the pool gave, for the gateway to improve on.
	 */
	public static void ask(Player bot, String situation, String poolLine) {
		if (!isEnabled() || bot == null || !bot.isBot())
			return;
		Map<String, Object> params = profile(bot);
		params.put("situation", situation);
		params.put("pool", poolLine == null ? "" : poolLine);
		offer("bot.event.ambient", params);
	}

	/**
	 * The answer waiting for a named bot, if any, in the channel asked for; a whisper answer is handed back for whichever channel the review is in.
	 * An expired answer is discarded.
	 *
	 * @return The line, or null when the gateway has not answered yet.
	 */
	public static Answer answerFor(Player bot, String channel) {
		if (!isEnabled() || bot == null)
			return null;
		Answer answer = ANSWERS.get(bot.getName());
		if (answer == null)
			return null;
		if (System.currentTimeMillis() - answer.at() > ANSWER_TTL_MILLIS) {
			ANSWERS.remove(bot.getName(), answer);
			return null;
		}
		if (!channel.equals(answer.channel()) && !"whisper".equals(answer.channel()))
			return null;
		if (ANSWERS.remove(bot.getName(), answer))
			return answer;
		return null;
	}

	/** What the gateway knows about a bot for its prompt: name, class, level, faction, place, health, gear and party. */
	public static Map<String, Object> profile(Player bot) {
		Map<String, Object> p = new HashMap<>();
		p.put("name", bot.getName());
		p.put("level", (int) bot.getLevel());
		p.put("class", bot.getPlayerClass().name());
		p.put("race", bot.getRace().name());
		p.put("faction", bot.getRace() == Race.ELYOS ? "Elyos" : bot.getRace() == Race.ASMODIANS ? "Asmodian" : bot.getRace().name());
		p.put("gender", bot.getGender().name());
		p.put("worldId", bot.getWorldId());
		p.put("place", BotChat.placeOf(bot));
		p.put("x", bot.getX());
		p.put("y", bot.getY());
		p.put("z", bot.getZ());
		p.put("hp", bot.getLifeStats().getCurrentHp());
		p.put("maxHp", bot.getLifeStats().getMaxHp());
		p.put("mp", bot.getLifeStats().getCurrentMp());
		p.put("maxMp", bot.getLifeStats().getMaxMp());
		p.put("kinah", bot.getInventory().getKinah());
		p.put("dead", bot.isDead());
		p.put("role", BotRole.of(bot).name().toLowerCase());
		StringBuilder gear = new StringBuilder();
		int shown = 0;
		for (Item item : bot.getEquipment().getEquippedItems()) {
			if (shown++ >= 24)
				break;
			if (gear.length() > 0)
				gear.append(", ");
			gear.append(item.getItemTemplate().getName());
		}
		p.put("gear", gear.toString());
		StringBuilder party = new StringBuilder();
		if (bot.isInTeam() && bot.getCurrentGroup() != null) {
			for (TeamMember<Player> member : bot.getCurrentGroup().getMembers()) {
				if (party.length() > 0)
					party.append(", ");
				party.append(member.getName());
			}
		}
		p.put("party", party.toString());
		return p;
	}

	private static void offer(String method, Map<String, Object> params) {
		Map<String, Object> event = new HashMap<>(params);
		event.put("method", method);
		if (!QUEUE.offerLast(event)) {
			QUEUE.pollFirst();
			QUEUE.offerLast(event);
		}
	}

	private static void drain() {
		while (true) {
			Map<String, Object> event;
			try {
				event = QUEUE.take();
			} catch (InterruptedException e) {
				Thread.currentThread().interrupt();
				return;
			}
			try {
				post(event);
			} catch (Exception e) {
				log.warn("LLM bridge: {} not delivered: {}", event.get("method"), e.toString());
			}
		}
	}

	private static void post(Map<String, Object> event) throws IOException, InterruptedException {
		HttpRequest.Builder request = HttpRequest.newBuilder(URI.create(baseUrl)).timeout(Duration.ofMillis(timeoutMillis))
			.header("Content-Type", "application/json").header("User-Agent", "aion-llm-bot")
			.POST(HttpRequest.BodyPublishers.ofByteArray(json(event).getBytes(StandardCharsets.UTF_8)));
		if (!token.isEmpty())
			request.header("Authorization", "Bearer " + token);
		HttpResponse<String> response = client.send(request.build(), HttpResponse.BodyHandlers.ofString(StandardCharsets.UTF_8));
		if (response.statusCode() == 204 || response.statusCode() == 404)
			return;
		if (response.statusCode() / 100 != 2) {
			log.warn("LLM bridge: {} reached the gateway but it answered HTTP {}: {}", event.get("method"), response.statusCode(), response.body());
			return;
		}
		Answer answer = parse(response.body());
		if (answer == null)
			return;
		ANSWERS.put(answer.bot(), answer);
	}

	/** @return The answer in a 200 response body, or null when it is not a usable line. */
	static Answer parse(String body) {
		if (body == null)
			return null;
		String trimmed = body.strip();
		if (!trimmed.startsWith("{"))
			return null;
		String bot = field(trimmed, "bot", "name", "target");
		String text = field(trimmed, "text", "line", "message");
		if (bot == null || bot.isBlank() || text == null || text.isBlank())
			return null;
		String channel = field(trimmed, "channel");
		if (channel == null || channel.isBlank())
			channel = "region";
		String to = field(trimmed, "to");
		return new Answer(bot.strip(), channel.strip().toLowerCase(), to == null ? null : to.strip(), text.strip(), System.currentTimeMillis());
	}

	/** @return The first of the names present as a JSON string field, unescaped, or null. */
	private static String field(String json, String... names) {
		for (String name : names) {
			int at = json.indexOf("\"" + name + "\"");
			while (at >= 0) {
				int i = at + name.length() + 2;
				while (i < json.length() && Character.isWhitespace(json.charAt(i)))
					i++;
				if (i < json.length() && json.charAt(i) == ':') {
					String value = stringAt(json, i + 1);
					if (value != null)
						return value;
				}
				at = json.indexOf("\"" + name + "\"", at + 1);
			}
		}
		return null;
	}

	private static String stringAt(String json, int from) {
		int quote = -1;
		for (int i = from; i < json.length(); i++) {
			char c = json.charAt(i);
			if (c == '"') {
				quote = i;
				break;
			}
			if (c != ' ' && c != '\t' && c != '\n' && c != '\r')
				return null;
		}
		if (quote < 0)
			return null;
		StringBuilder out = new StringBuilder();
		for (int i = quote + 1; i < json.length(); i++) {
			char c = json.charAt(i);
			if (c == '\\' && i + 1 < json.length()) {
				char next = json.charAt(++i);
				switch (next) {
					case 'n' -> out.append('\n');
					case 't' -> out.append('\t');
					case 'r' -> out.append('\r');
					case '"', '\\', '/' -> out.append(next);
					case 'u' -> {
						if (i + 4 >= json.length())
							return null;
						try {
							out.append((char) Integer.parseInt(json.substring(i + 1, i + 5), 16));
						} catch (NumberFormatException e) {
							return null;
						}
						i += 4;
					}
					default -> out.append(next);
				}
			} else if (c == '"')
				return out.toString();
			else
				out.append(c);
		}
		return null;
	}

	/** The bare minimum JSON writer for the value kinds a profile holds: strings, numbers, booleans and null. */
	static String json(Object value) {
		if (value == null)
			return "null";
		if (value instanceof Number || value instanceof Boolean)
			return value.toString();
		if (value instanceof Map<?, ?> map) {
			StringBuilder b = new StringBuilder("{");
			for (Map.Entry<?, ?> e : map.entrySet()) {
				if (b.length() > 1)
					b.append(',');
				b.append(quote(String.valueOf(e.getKey()))).append(':').append(json(e.getValue()));
			}
			return b.append('}').toString();
		}
		return quote(String.valueOf(value));
	}

	private static String quote(String text) {
		StringBuilder b = new StringBuilder(text.length() + 2).append('"');
		for (int i = 0; i < text.length(); i++) {
			char c = text.charAt(i);
			switch (c) {
				case '"' -> b.append("\\\"");
				case '\\' -> b.append("\\\\");
				case '\n' -> b.append("\\n");
				case '\r' -> b.append("\\r");
				case '\t' -> b.append("\\t");
				default -> {
					if (c < 0x20)
						b.append(String.format("\\u%04x", (int) c));
					else
						b.append(c);
				}
			}
		}
		return b.append('"').toString();
	}

	private static String trimUrl(String url) {
		String u = url == null ? "" : url.strip();
		while (u.endsWith("/"))
			u = u.substring(0, u.length() - 1);
		return u;
	}
}
