package com.aionemu.gameserver.playerbot;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.LinkedHashMap;
import java.util.Map;

import org.junit.jupiter.api.Test;

import com.aionemu.gameserver.playerbot.BotEventBridge.Answer;

/**
 * The bridge's wire shape, read and written without a gateway: what a profile becomes as JSON and what an answer from the gateway has to look
 * like to be said.
 */
class BotEventBridgeTest {

	@Test
	void aProfileIsWrittenAsJsonWithItsStringsEscaped() {
		Map<String, Object> profile = new LinkedHashMap<>();
		profile.put("name", "Lorn");
		profile.put("level", 42);
		profile.put("dead", false);
		profile.put("place", "Basfelt \"Village\"\n");
		assertEquals("{\"name\":\"Lorn\",\"level\":42,\"dead\":false,\"place\":\"Basfelt \\\"Village\\\"\\n\"}", BotEventBridge.json(profile));
	}

	@Test
	void anAnswerNeedsABotAndALine() {
		Answer answer = BotEventBridge.parse("{\"bot\":\"Lorn\",\"channel\":\"region\",\"text\":\"Morning, all.\"}");
		assertEquals("Lorn", answer.bot());
		assertEquals("region", answer.channel());
		assertEquals("Morning, all.", answer.text());
		assertNull(BotEventBridge.parse("{\"bot\":\"Lorn\"}"));
		assertNull(BotEventBridge.parse("{\"text\":\"Morning, all.\"}"));
		assertNull(BotEventBridge.parse("not json"));
		assertNull(BotEventBridge.parse(""));
	}

	@Test
	void anAnswerWithoutAChannelIsARegionLine() {
		assertEquals("region", BotEventBridge.parse("{\"name\":\"Lorn\",\"message\":\"hi\"}").channel());
	}

	@Test
	void aWhisperAnswerCarriesThePlayerItGoesTo() {
		Answer answer = BotEventBridge.parse("{\"bot\":\"Lorn\",\"channel\":\"whisper\",\"to\":\"Tester\",\"text\":\"On my way.\"}");
		assertEquals("whisper", answer.channel());
		assertEquals("Tester", answer.to());
		assertTrue(answer.at() > 0);
	}
}
