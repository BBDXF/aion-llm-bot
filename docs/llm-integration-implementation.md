# LLM 集成实现说明（最小改动复用版）

本文对应 [llm-integration-design.md](llm-integration-design.md) 的落地实现，记录**实际做了什么、改在哪、怎么验证**，以及与本设计文档的差异。

## 0. 复用关系与边界

| 层 | 来源 | 本仓库位置 |
|---|---|---|
| 游戏服务端基座 | [FayneDre/aion-server-playerbots](https://github.com/FayneDre/aion-server-playerbots) `main`，**不 fork**，CI 检出后 `git apply` | `server/patch/aion-llm-bridge.patch`（8 个文件，+532/-1） |
| Go 网关 | [BBDXF/wow-llm-ac-bot](https://github.com/BBDXF/wow-llm-ac-bot) `a5297f6` 的 `gateway/`，改为 Aion 接入 | `gateway/`（module `github.com/BBDXF/aion-llm-bot/gateway`） |
| 容器 | 单容器：chat → login → gateway → game | `docker/Dockerfile`、`docker/entrypoint.sh`、`docker/docker-compose.yml` |
| CI | GitHub Actions 三 job | `.github/workflows/build.yml` |

服务端改动边界（与设计一致，只碰这几处）：

- 新增 `com.aionemu.gameserver.playerbot.social.BotEventBridge`（`social` 包，`ModuleLayersTest` 要求 social 不能依赖模块根包；`PlayerBotService` 在根包 import 它）。
- `BotChat`：`sayLine`/Trade/`sayLater` 先取网关答案，没有就用词库原句；`onPlayerChat`/`onWhisperToBot` 把玩家发言交给网关。
- `CM_CHAT_MESSAGE_PUBLIC`（`NORMAL`/`SHOUT`）、`CM_CHAT_MESSAGE_WHISPER`：各一行钩子。
- `PlayerBotConfig` + `game-server/config/main/playerbot.properties`：4 个配置项。
- 新增 `BotEventBridgeTest`（4 个单测）。
- **没有**改动游戏玩法逻辑、`BotInbox`、`BotCommands`、`BotChatLines`、任何发包路径语义。

## 1. 事件面（Java → 网关）

`BotEventBridge` 在 `PlayerBotService.onStartUp()` 中 `start()`（仅 `playerbot.enable=true` 时启动），单虚拟线程消费有界队列，用 JDK `HttpClient` 向 `gameserver.playerbot.llm.url` **POST JSON**：

```json
{"method":"bot.event.player_chat","params":{"name":"Lorn","level":42,"faction":"Elyos", ...,
 "channel":"say|shout|whisper|region|trade|group","from":"Andy","text":"...","to":"Lorn"}}
{"method":"bot.event.ambient","params":{"name":"Lorn", ..., "situation":"region|trade|reaction","pool":"原词库句"}}
```

- `player_chat` 是在**玩家**发言时发出（`say`/`shout` 为公开聊天，`whisper` 为目标 bot），由网关决定哪个 bot 回应。
- `ambient` 是在 bot 即将说词库句时发出（Region / Trade / 延迟的 Region 反应），网关可改写或保持原句。
- 网关 `200` 返回 `{"bot","channel","to","text"}`，`204` 表示不回应。答案放入 `ANSWERS`（按 bot 名，带 TTL），Java 侧 `BotEventBridge.answerFor(bot, channel)` 在 `BotChat` 下次发言时读取；**没等到答案就照发词库原句**，因此网关超时/离线对游戏无副作用。
- 配置（`game-server/config/main/playerbot.properties`）：

| key | 默认 | 说明 |
|---|---|---|
| `gameserver.playerbot.llm.enable` | `false` | 总开关 |
| `gameserver.playerbot.llm.url` | `http://gateway:8790/aion/events` | 网关事件入口 |
| `gameserver.playerbot.llm.token` | 空 | 非空时以 `Authorization: Bearer` 发送 |
| `gameserver.playerbot.llm.timeout_ms` | `3000` | HTTP 超时 |

**为什么不用 WebSocket**：Aion 侧没有 Lua 模块可承载长连接，Java 端用同步 HTTP 一次请求完成"事件进、答案出"（网关内存里完成 LLM 调用），无需在服务端维护连接与重连。网关仍保留 WoW 的 bridge WS 服务（`bot.query.*` 的请求处理器仍注册在里面），但 Aion 路径不依赖它（`Bridge == nil` 时也能工作，只是不向 WS 推送 `bot.say`）。

## 2. 网关侧（`gateway/`）

### 2.1 `internal/aionevents`（新增）

`:8790` `/aion/events` 的 HTTP handler：

- `POST`、Bearer 校验（`AION_LLM_TOKEN` 非空时）、body ≤ 1 MiB、JSON 解码失败 400。
- `bot.event.player_chat` → `Agent.ReplyToChat(botName, from, text, channel)`；`bot.event.ambient` → `Agent.ReplyToAmbient(botName, situation, pool)`。
- 事件里的 profile/state 记在内存（`profiles`/`states` map，按 bot 名），并由 `RegisterRequestHandler("bot.query.profile" / "bot.query.state" / "bot.list_active")` 通过 bridge WS 回答查询；Java 侧不需要发任何查询。
- `sayOf`：`whisper` 回给 `from`；`say`/`shout` 映射到服务端的 `shout`（服务端本地发言走 `ChatType.SHOUT` 广播）；`region`/`trade`/`group` 原样；`ambient` 的 `reaction` 是 `region` 行。

### 2.2 `internal/agent`

- `Agent.decideInner` 拆为 `decideInner`（包装）+ `decideNamed(ctx, botGuid, botName, userMsg, fallback, channel, onReset, autonomous) (string, error)`；`fetchProfile`/`stateFor` 多一个 `botName` 参数；`labelOf(botGuid, botName)` 用于日志。
- `ReplyToChat` / `ReplyToAmbient`：Aion 的两个入口，返回要说的句子（`""` = 不说）。
- 过滤：`ReplyToChat` 跳过 `//bot` 类命令（`IsPlayerbotCommand`）；`RequireCJK`（`ShouldForwardToModel`）在文本包含该 bot 名时放行（如英文 "Lorn come here"）；`say`/`region` 只有点名 bot 才进入模型，`whisper` 总是进入模型。
- 人格/提示词改为 Aion：persona 表的种族 id 0/2 为 Elyos、1/3 为 Asmodian（事件里的 `Race` 枚举 `ASMODIANS` 映射到 1）；事件里的 `class` 是 `PlayerClass` 枚举名，`aionevents.classIDs` 映射到 0..16。
- bot 名映射：`nameKey(name)` = 小写名字的 FNV-32a 哈希（作为 `botGuid`），`a.names` 记住原名。

### 2.3 控制面（`bot_act` → `bot-commands.txt`）

- 新增 `internal/botctl/aion.go` 的 `FileRunner`：把 `follow`/`stay` 写成 `stop <name>`，`roam` 写成 `auto <name>`，追加到 `bot-commands.txt`（`BotInbox` 每 3 秒轮询，文件相对游戏服务器工作目录，容器里是 `/opt/aion/game-server/bot-commands.txt`）。拒绝换行和未知模式（防注入）。
- `agent/behavior.go` 的 `behaviorCommands` 在 runner 为 `FileRunner` 时返回 Aion 词；`aionBehaviorRule` 替代 WoW 的 `behaviorRule`，**明确告诉模型 Aion 没有"跟随"命令**（组队 bot 自己跟队长，`BotGroupManager.leaderToFollow`），只有 `roam`（`auto` 开关）和 `stay`（`stop` 脱离战斗）。
- WoW 的 console/SOAP 路径保持不变。
- 默认 `allow_behavior=false`，需要 `AION_LLM_ALLOW_BEHAVIOR=true` 才让模型动 `bot_act`（实验性）。

### 2.4 配置（`internal/config`，`cmd/gateway/main.go`）

`AionConfig{Listen ":8790", Path "/aion/events", Token, CommandsFile}`；环境变量统一加 `AION_LLM_*` 前缀（`WOW_LLM_*` 仍兼容）：

`AION_LLM_BASE_URL / MODEL / API_KEY / WEBUI_LISTEN / WEBUI_PASSWORD / MCP_LISTEN / DB_DSN / AION_LISTEN / AION_TOKEN / AION_COMMANDS_FILE / BRIDGE_LISTEN / INSECURE_SKIP_VERIFY / ALLOW_BEHAVIOR / REQUIRE_CJK / AMBIENT_PROBABILITY / REPLY_COOLDOWN_SECONDS / ENABLE_THINKING`

- `LLM.APIKey()`：`WOW_LLM_API_KEY` → `AION_LLM_API_KEY` → `OPENAI_API_KEY`。
- `AION_LLM_CONFIG` 等价于 `-config`。
- 启动时**不加载配置文件**则 `storePath` 为空：仪表盘上的热修改只作用于当前进程，不会写出一份没人读的 `config.yaml`（容器即此模式）。
- 清理：删除 `internal/gameparams`（WoW 一键镜像的 `gameparams.env` 接口及其仪表盘 UI）；WebUI/MCP 的 `serverInfo` 名称改为 `aion-llm-bot`。

## 2.5 版本搭配（客户端 / 服务端 / 运行环境）

| 层 | 需要什么 | 从哪里来 | 目前镜像里的值 |
|---|---|---|---|
| 游戏客户端（玩家电脑） | **Aion 4.8 NA** 客户端 + Beyond Aion 的 `version.dll`（放客户端 `bin32`、`bin64`） | 上游 `FayneDre/aion-server-playerbots` README（Internet Archive 的 `Aion 4.8 NA.7z`、`beyond-aion/aion-version-dll` 最新 release）；**不在本仓库/镜像里** | 无（只暴露 7777 游戏端口、2106 登录端口；`REALM_ADDRESS` 必须是客户端可访问的宿主机 IP） |
| 服务端基座 | `FayneDre/aion-server-playerbots` 的 `main` 分支（Aion 4.8 emulator，`4.8-SNAPSHOT`，含 playerbot 模块） | CI 每次构建 `actions/checkout` 该仓库 `main`，再 `git apply server/patch/aion-llm-bridge.patch` | 构建时 `main` 的 HEAD（写文档时 `2b509de`，2026-11-18）；**未钉到 tag/commit**，上游推进后补丁可能要重基 |
| Java | JDK 25（上游 `pom.xml` `maven.compiler.release=25`） | CI `setup-java@v5` temurin 25；镜像运行阶段 `eclipse-temurin:25-jdk` | Temurin 25 |
| 数据库 | MySQL 8（表结构由三份 `sql/aion_{gs,ls,cs}.sql` 建） | `docker/docker-compose.yml` 的 `mysql:8`；镜像本身不含 MySQL | MySQL 8 |
| 网关 | Go 1.25（`gateway/go.mod`） | `docker/Dockerfile` 构建阶段 `golang:1.25` | 静态编译进镜像 |

自建（不使用镜像）时同样要求：JDK 25 + Maven，`mvn package` 产出 `game-server` / `login-server` / `chat-server` 三个 zip，按各自 `sql/*.sql` 初始化数据库，本地覆盖配置写 `config/mygs.properties`、`myls.properties`、`mycs.properties`（与本仓库 `docker/entrypoint.sh` 的写法一致）。

> 注意：4.8 客户端版本绑定的是上游服务端代码的协议实现；如果上游 `main` 后来升级了协议版本，要同步换客户端，不能只更新镜像。`version.dll` 必须匹配客户端主版本（4.8）。

## 3. 容器（`docker/`）

单容器 `ghcr.io/bbdxf/aion-llm-bot:edge`：

- 构建阶段：`golang:1.25` 编 gateway（`CGO_ENABLED=0`）；`eclipse-temurin:25-jdk` 运行；`AION_DIST` 构建参数指向 CI 产出的 `game-server/ login-server/ chat-server/`（含 `config/`、`libs/`、`start.sh`、`data/`、`sql/`）。
- 入口 `entrypoint.sh`：
  - 只写 `./config/mygs.properties`、`myls.properties`、`mycs.properties` 三个覆盖文件（`PropertiesUtils` 后读的键覆盖 `main/`、`network/` 默认值）。
  - 等 MySQL（`mysqladmin ping`），若 `aion_gs`/`aion_ls`/`aion_cs` 表数为 0 则建库并导入 `sql/*.sql`；在 `aion_ls.gameservers` upsert `(id, '*.*.*.*', AION_GS_PASSWORD)`。
  - 依次启动 chat(9021/10241) → login(9014/2106) → gateway(:8790，MCP 127.0.0.1:8788) → game(7777)；`populate = ${AION_PLAYERBOT_POPULATE:-AUTO}`（替换原 stock 列表），聊天频道语言 `AION_CHAT_LANGUAGE=EN`，`chatserver.enable=true` 且 CS/GS 密码对齐，login 密码 = `AION_GS_PASSWORD`。
  - 日志全部到 stdout；`trap` + `wait -n`，任一进程退出则收掉全部。
- `docker-compose.yml`：`mysql:8` + `aion`，端口 7777/2106/10241/7790/8789（8788 MCP 默认不发布）。

```bash
export AION_LLM_API_KEY=sk-...
export AION_LLM_WEBUI_PASSWORD=change-me
export REALM_ADDRESS=192.168.1.10     # 客户端连的 IP
docker compose -f docker/docker-compose.yml up -d
# 仪表盘 http://<host>:8789   游戏服 7777 / 登录 2106 / 聊天 10241 / bot 网页 7790
```

> 诚实说明：**镜像构建与启动脚本未在本机运行**（无本地编译/构建授权），只在 CI 完成了构建与推送；`entrypoint.sh` 做过 `bash -n`，属性键与上游 `config/main|network/*.properties` 逐项对照过。首次实际运行仍需观察服务启动日志。

## 4. CI（`.github/workflows/build.yml`）

| job | 做什么 |
|---|---|
| `java` | 检出 `FayneDre/aion-server-playerbots@main` → `git apply server/patch/aion-llm-bridge.patch` → 提交（让 git-commit-id 插件看到干净树）→ JDK 25 temurin + maven 缓存 → `mvn -B -T 4 -Dmaven.source.skip=true -Dmaven.test.skip=false test` → `mvn -B -T 4 -Dmaven.source.skip=true -pl :game-server,:login-server,:chat-server -am package` → 解压三个 zip（去掉顶层 `$s/` 目录）到 `dist/$s` + 拷贝 `sql/` → 上传 `aion-dist` artifact |
| `go` | `setup-go` 用 `gateway/go.mod`，`go vet ./...`、`go test ./...` |
| `image` | 下载 `aion-dist`，校验 `dist/<s>/{start.sh,libs,config/network/database.properties}`、`data/static_data`、`data/geo`、三份 `sql/*.sql`；buildx 构建 `linux/amd64`，推 `ghcr.io/bbdxf/aion-llm-bot:edge` 和 `:<sha>`，`cache-from/to type=gha`，build-arg `AION_DIST=dist` |

最近一次成功运行证据（2026-12-29，run `52433187251`，代码 commit `68e2a39`；其后仅文档提交）：

- Java：`Tests run: 774, Failures: 0, Errors: 0, Skipped: 0`，其中 `BotEventBridgeTest` 4/4；`package` `BUILD SUCCESS`。
- Go：`go vet` / `go test ./...` 全绿（含新增 `aionevents`、`botctl`、`agent` 的 Aion 单测）。
- Image：`ghcr.io/bbdxf/aion-llm-bot:edge` + `:68e2a39c…` 推送成功，digest `sha256:bc186f97d11f7ed08e4daad5be5788d46ea81f525d3c81fbce5ea83e3e77c449`。

## 5. 与设计文档 / WoW 原版的差异与已知限制

- **分支覆盖有限**：Aion 侧没有 Lua 热改层；事件只有玩家聊天（say/shout/whisper）与 bot 词库句改写两类。组队/交易/击杀等事件未接（`BotChat` 已有 `onPlayerChat`/`onWhisperToBot` 钩子，其余如升级/死亡反应仅走 `sayLater` 的 ambient 改写）。
- **跟随不是命令**：`follow` 与 `stay` 都映射为 `stop <name>`，`roam` 才是 `auto <name>` 开关；无法让模型指挥 bot 走到玩家身边（需要坐标，事件里没有）。
- **bot 身份**：网关按名字哈希做 `botGuid`，profile 来自事件负载而非数据库查询（Aion 的 `aion_gs` 表结构未接 `worlddb`）；旧的 `worlddb`（AzerothCore 的 `acore_*` 表）与 AH bot / levelmgr / restarter / gameparams 等 WoW 一键镜像能力在 Aion 容器里不启用。
- **`RequireCJK` 默认仍为 true**：中文环境下按设计只处理以中文开头的玩家发言；英文点名 bot 的行会被放行；容器可设 `AION_LLM_REQUIRE_CJK=false` 放开。
- **上限**：Java 侧队列/答案表有界，网关超时即回退词库句；`ambient` 默认概率门控（`AION_LLM_AMBIENT_PROBABILITY`）。
- 上游仍是 `FayneDre` 的 `main`：上游更新后补丁可能需要重基（CI 会在 `git apply` 或测试阶段先报出来）。
