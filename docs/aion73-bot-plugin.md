# 7.3 Bot 插件（99MaxAE 基座）+ 网关接入

本文档记录在 99MaxAE 7.3 基座（`/tmp/opencode/aion99`，Aion-Lightning 谱系）上实现的
**最小 LLM 聊天桥 bot 插件**，以及它与仓库内 Go 网关（`gateway/`）的事件契约。

> 背景见 `docs/aion73-source-investigation.md`。本插件是对闭源 jar `GG_Robot`
> （无发言面）的替代方案：在**可编译、有源码**的基座上自建 headless bot + 聊天桥。

## 1. 决策摘要

- **不开源 jar 字节码注入**：`GG_Robot` 是伴侣机器人，控制面（`:8801` socket）有但
  **发言面完全缺失**（无 `SM_MESSAGE`/`ChatType`），在闭源 jar 里造发言面脆弱难维护。
- **在 99MaxAE 基座重编译**：基座已验证可完整编译（Ant + Temurin 8），聊天钩子类齐全，
  是唯一可维护、可端到端验证的路径。
- **网关复用仓库现有 `gateway/`**（Go，已本地编译 + 单测全过），零改动。

## 2. 插件文件（99MaxAE 基座 `AL-Game/src/...`）

| 文件 | 作用 |
|---|---|
| `configs/main/PlayerBotConfig.java` + `config/main/playerbot.properties` | 开关 + 网关 URL/token/超时 |
| `playerbot/BotSpawner.java` | 用 `PlayerService.newPlayer` 建 **headless Player**（无 socket），放进世界 |
| `playerbot/social/BotEventBridge.java` | JDK 8 版事件桥：`HttpURLConnection` POST + 有界队列 + 应答表 |
| `playerbot/social/BotChat.java` | 玩家聊天 → 网关；网关应答 → bot 广播/私聊回复 |

**钩子（改动基座现有文件）：**
- `network/aion/clientpackets/CM_CHAT_MESSAGE_PUBLIC.java`：`NORMAL`/`SHOUT` 分支加
  `BotChat.onPlayerChat(...)`。
- `network/aion/clientpackets/CM_CHAT_MESSAGE_WHISPER.java`：receiver 是 bot 时改走
  `BotChat.onWhisperToBot(...)`。
- `configs/Config.java`：注册 `PlayerBotConfig`。
- `GameServer.java`：`startServers()` 里启动 `BotEventBridge.start()`。

**JDK 8 约束**：基座要 Java 8，故桥用 `HttpURLConnection`（不能像 4.8 用
`java.net.http`），且 SLF4J 日志只支持 ≤2 个 `{}` 占位（第三个必须是 `Marker`）。

## 3. 事件契约（与 `gateway/` 对齐）

桥向 `PlayerBotConfig.LLM_URL`（默认 `http://127.0.0.1:8790/aion/events`）POST JSON：
`{"method":"bot.event.player_chat","from":...,"channel":"say|shout|whisper","text":..., ...}`。

网关（`gateway/internal/aionevents`）应答 `bot`/`text`（+可选 `channel`/`to`），
桥把应答存进 `ANSWERS`，由 `BotChat` 让指定名字的 bot 说出去。私聊走 `answerFor(bot,"whisper")`
轮询后 `SM_MESSAGE` 回给玩家。

## 4. 如何启用（服务端）

```bash
# 基座
export JAVA_HOME=/home/andy/.local/jdk8/jdk8u514-b01
export PATH="$JAVA_HOME/bin:$PATH"
sh AL-Tools/Ant/bin/ant -f AL-Game/build.xml dist   # 产物在 /tmp/opencode/Server/AL-Game/

# 网关
cd gateway && go build ./...
```

1. 跑网关，监听 `:8790/aion/events`（`config.example.yaml` 的 `aion` 段）。
2. 在基座 `config/main/playerbot.properties` 打开 `gameserver.playerbot.llm.enable=true`，
   指向网关地址。
3. 起 GS。玩家在普通/喊话频道发言即进网关；网关应答由 bot 说回。用
   `BotSpawner.spawn(name, race, classId, level, worldId)` 预先放几个 bot 进世界。

## 5. 验证状态（2026-12-30）

- ✅ 99MaxAE 7.3 基座 + 本插件 **BUILD SUCCESSFUL**（2683 源文件）。
- ✅ 产物 `99MaxAE-Game-7.3.jar` 内含 `BotSpawner`、`BotChat`、`BotEventBridge`。
- ✅ 网关本地构建 + 单测通过（前置工作已确认）。
- ⏳ 端到端需你自己用客户端连服跑通（本机无 Windows 客户端）。

## 6. 后续

- 网关侧可加"预置 bot 发言/位置"的调度，让 bot 更接近闭源伴侣机器人的观感。
- 若想用本地 jar 的 `GG_Robot` 控制面（`:8801` spawn/despawn），可在网关加一个 runner
  发 `on-<accountId>-<robotId>` / `off-<robotId>` 命令，但发言面仍需 jar 注入（不建议）。
