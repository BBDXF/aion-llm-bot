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
3. 起 GS。玩家在普通/喊话频道发言即进网关；网关应答由 bot 说回。
4. **预置 bot 名单**：`gameserver.playerbot.bots`（逗号分隔
   `name:race:classId:level[:worldId]`，race 0=Elyos/1=Asmodian，classId 见
   `PlayerClass` 0..17，worldId 省略=阵营出生图），GS 启动末尾（`startServers()` 里
   `BotEventBridge.start()` 之后）调 `BotSpawner.spawnPredefined()` 逐个生成。默认
   `Alice:0:0:10,Brutus:1:1:10`。容器里对应环境变量 `AION_PLAYERBOT_BOTS`（置空=不生成）。
   单条格式错误只记一条 warn 并跳过，其余照常生成。

## 5. 验证状态（2026-12-30）

- ✅ 99MaxAE 7.3 基座 + 本插件 **BUILD SUCCESSFUL**（2683 源文件）。
- ✅ 产物 `99MaxAE-Game-7.3.jar` 内含 `BotSpawner`、`BotChat`、`BotEventBridge`。
- ✅ 网关本地构建 + 单测通过（前置工作已确认）。
- ⏳ 端到端需你自己用客户端连服跑通（本机无 Windows 客户端）。

## 6. 后续

- 网关侧可加"预置 bot 发言/位置"的调度，让 bot 更接近闭源伴侣机器人的观感。
- 若想用本地 jar 的 `GG_Robot` 控制面（`:8801` spawn/despawn），可在网关加一个 runner
  发 `on-<accountId>-<robotId>` / `off-<robotId>` 命令，但发言面仍需 jar 注入（不建议）。

## 7. Docker 镜像（`ghcr.io/bbdxf/aion-llm-bot:edge-aion73`）

7.3 线现在也有自己的容器镜像，和 4.8 主线分开打标签，互不覆盖：

- **文件**：`docker/Dockerfile.aion73`（JDK 8 运行时 `eclipse-temurin:8-jre` + 网关构建段）、
  `docker/entrypoint.aion73.sh`、`docker/docker-compose.aion73.yml`。
- **构建**：CI 的 `build73` 用 Ant 产 `Server/AL-Game`、`Server/AL-Login`、`Server/AL-Chat`
  （`aion73-dist` artifact），`image73` 下载后 `docker build -f docker/Dockerfile.aion73
  --build-arg AION73_DIST=dist73`，推送 `:edge-aion73` 和 `:aion73-<sha>`。
- **目录**：镜像里是 `/opt/aion/AL-{Game,Login,Chat}`（各含 `libs/`、`config/`、`data/`、
  `sql/`），网关在 `/opt/gateway/gateway`。
- **入口脚本**做的事：
  1. 写 `AL-*/config/my{gs,ls,cs}.properties` 覆盖项（`mygs.properties` 是 7.3 基座自带的
     覆盖入口）：DB（`al_server_gs` / `al_server_ls`，库名沿用基座默认）、GS↔LS/CS 地址与
     密码、`gameserver.country.code=5`、`gameserver.lang=en`，以及插件键
     `gameserver.playerbot.llm.enable/url/token/timeout_ms`、`gameserver.playerbot.ai.enable`。
  2. 改写 `AL-Game/config/network/ipconfig.xml` 的 `default` 为 `REALM_ADDRESS`（基座用
     IPConfig 默认地址向客户端和 LS/CS 通告可达地址）。
  3. 等 MySQL，首次启动建库并导入 `AL-Game/sql/al_server_gs.sql`、`AL-Login/sql/al_server_ls.sql`，
     在 `al_server_ls.gameservers` 里写入 `(id=GS_ID, mask='*', password=GS_PASSWORD)`。
  4. 依次起 AL-Chat（10241 / 9021）、AL-Login（2106 / 9014）、Go 网关（`:8790`，仪表盘 `8789`）、
     AL-Game（7777）；任一进程退出即停容器，三份 `log/console.log` tail 到 stdout。
- **与 4.8 的差异**：4.8 的 `gameserver.network.client.connect_address` 在 7.3 基座不存在（7.3 用
  `gameserver.network.client.host` 绑定）；7.3 没有 playerbot addon 页面（7790）和 `/bot`
  指令池，bot 是插件 `BotSpawner.spawn(...)` 建的无 socket 玩家，靠 `gameserver.playerbot.bots`
  预置名单在启动时生成（容器环境变量 `AION_PLAYERBOT_BOTS`，默认两个）；7.3 无 chat-server SQL
  （CS 不连库，故不建 `aion_cs`）。
- **验证状态（2026-12-31）**：CI run `52884629222` 五 job 全绿（含 `image73`），已推送
  `ghcr.io/bbdxf/aion-llm-bot:edge-aion73` 与 `:aion73-1582d4f`（manifest list digest
  `sha256:a352c54b…`；镜像约 68MB 层含 `AL-Game`）。**未在真实 7.3 客户端上跑过端到端**
  （本机无 7.3 客户端），镜像启动、DB 导入、网关应答只有静态检查与 CI 构建证据。
