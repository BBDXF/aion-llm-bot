# Aion PlayerBot 生态调查

调查时间：2026-12-28。覆盖 Aion 4.8（Beyond 4.8 重制）及 5.8 社区版。

> 说明：本调查修正了早先 "Aion 没有 bot，只能做聊天扩展" 的错误结论。Aion 存在成熟的**服务端内嵌假玩家**生态，
> 不是外挂/多开，而是一个真账号级的 `Player` 实体的服务端内测版本。

## 1. 三条 PlayerBot 分支（可当基座的）

### 1.1 AngelShade/Aion-Aetherfall-4.8-Repack

- **仓库**：`https://github.com/AngelShade/Aion-Aetherfall-4.8-Repack`，分支 `4.8`
- **热度**：★21 · fork 8 · 最后 push 2026-12-27 · 最新 release `v0.98.25`（2026-12-27）
- **语言/基座**：Java，Aion 4.8 NA（Beyond 4.8 重制）；一键整合包包含客户端 + 服务端 + Java + MariaDB + HUB 启动器 + 自动更新
- **bot 目录**：`game-server/src/com/aionemu/gameserver/services/playerbot/`，约 **280 个 Java 文件**
- **能力**：
  - 独立世界 bot + 自己/他人的离线角色组成的 party companions + 生成的招募 companion，PvE 优先
  - 跟随、站位/阵型、战斗、任务共享、掉落/交易预检
  - 官方 README 明确：**"not yet a complete replacement for AzerothCore Playerbots"**，大量 parity 工作未完成
- **控制面**：`PlayerBotHttpService.java` 内嵌 HTTP 服务
  - `GET /market/companions/state`（查询）
  - `POST /market/companions/action`（变更）
  - 校验：需要游戏 `session_id` + `WebUiConnection.sameOrigin(exchange)` + 一次性 ticket；**本意是客户端内嵌浏览器专用，不能直接当外部网关的控制面**
- **事件钩子位置**：
  - `PlayerBotSocialChat.heard()` —— 玩家聊天入口
  - `PlayerBotFindGroup.java` 的 `heard(...)` —— 组队/招募对话（含 WHISPER / GROUP / REGION）
  - `PlayerBotActivityChat.java` + `config/playerbots/activity-chat.tsv` —— 模板短语池（`ACTIVITY<tab>line`，纯 ASCII，`$n`/`$q` 变量）
- **配置**（`game-server/config/playerbots/*.properties`）：
  - `playerbots.properties`、`features.properties`、`population-management.properties`、`economy.properties`、`navigation.properties`、`pvp.properties`、`road-merchants.properties`、`road-wardens.properties`、`stigma-builds.properties`
  - 开关类（companion、findgroup、legion invite、population）**冷加载，需重启生效**
- **参考来源**：`third-party/playerbots/scope-references/` 记录了从 WoW Playerbots C++ 参考移植的代码范围

**评价**：最像 WoW 方案的成熟基座，但控制面为客户端内嵌设计，需要自己另开对外通道。

### 1.2 FayneDre/aion-server-playerbots + FayneDre/echoes-of-atreia-launcher

- **仓库**：`https://github.com/FayneDre/aion-server-playerbots`（★0 · 2026-11-18）；配套 `echoes-of-atreia-launcher`（TypeScript，2026-11-18）
- **类型**：fork 自 `beyond-aion/aion-server`（★188，Java 25）；bot 是**独立模块** `game-server/src/com/aionemu/gameserver/playerbot/`
  （ai / combat / economy / lifecycle / movement / navmesh / positioning / social / world / addon）
- **收益**：上游持续合并，bot 模块可独立演进；launcher 一键安装 + 设置 UI
- **能力**：
  - 约 **1000 个 bot**，26 张开图 + 45 副本 navmesh
  - 人口导演（pool + director 保活）、职业成长、装备、战斗 playbook（6 个职业已验证）
  - 组队/副本/寻队窗（tank + healer + support 自动补全）
  - 首都经济（私店/拍卖行）、社交（Region/Trade/FindGroup/首都喊话，法/英双语）
  - 对玩家的请求：组队/决斗/好友/交易/军团
- **控制面（最适合外部网关）**：
  1. `BotInbox.java` —— **读服务器目录下 `bot-commands.txt`，每 3 秒轮询；行内容作为 `//bot` 后参数执行；日志输出 `BOT INBOX`**。这是最易接入的文件级控制面。
  2. `//bot` GM 命令（`docs/bot-commands.md`）：populate / create / delete / clear / spawn / despawn / squad / give / speech / note ...；`commands.properties` 里 `bot = 0`，**允许任何玩家使用**
  3. `AddonWebServer`（端口 **7790**）：`/addon/combat-meter`、`/addon/version` 等只读/展示页
- **语言/社交实现**：
  - `social/BotChat.java` 通过自定义包 `SM_CS_BOT_MESSAGE` 让 chat-server 代 bot 发 Region/Trade/FindGroup 消息
  - `BotChatLines` / `game-server/data/bot_chat/chat_{fr,en}.txt` —— **模板短语池**，无 LLM
  - `BotRequests.answer(kind, situation)` —— 统一决策纯函数：接受/拒绝/不理
  - `docs/social/how-it-works.md` 明确现状："A bot never starts a request of its own；whispers go unanswered"
- **文档**：`docs/roadmap.md`、`docs/built.md`、`docs/known-limits.md`、`docs/population/how-it-works.md`、`docs/social/history/*`

**评价**：**控制面最好接**（文件指令 + `//bot` 命令 + HTTP 看板），模块化最干净，覆盖最广（双阵营 + 26 图 + 45 副本）。

### 1.3 rrfarmer/BeyondAionSharp

- **仓库**：`https://github.com/rrfarmer/BeyondAionSharp`，分支 `main`
- **热度**：★18 · fork 4 · 最后 push 2026-12-27
- **语言**：C#，.NET 10 重写，独立历史/分支/发布
- **架构特殊点 —— companion seats 协议**（`docs/companion-live-host.md`）：
  - 服务端 `AION_COMPANIONS=true`、`AION_COMPANION_ACCOUNTS=companion*`
  - 玩家 `.companion cleric` → 服务端 `CompanionService` 在等待中的 seat 账号上生成 companion 角色
  - **外部 host**（`tools/Aion.LiveBots` + `scripts/live/companion-host.ps1`，仅客户端协议）登录该账号进入世界代打
  - 也就是说：**LLM 逻辑必须写在外部 host 进程中，而不是服务端内**
- **覆盖**：`docs/companion-bots.md` 说明 27 个 Asmodian 档案，仅部分地图（Ishalgen/Altgard/Morheim/Pandaemonium/Marchutan Priory/NTC/Haramel）
- **看板**：`tests/Aion.Bots/Dashboard/LiveBotDashboard.cs` —— 只读 17880 看板，无控制端点
- **实验轨迹**：`docs/bot-learning-phase0..2*.md`（bot 学习/评估实验）、`docs/bot-monitor.md`、`scripts/live/attachment-controller`
- **Docker 一键**：`docker/deploy.ps1|sh` + `docker/README.md`，带 `docker/bots/overlay*` 和 `docker/companionhost`

**评价**：companion-seat 协议是**最清晰的"外部网关驱动 bot"端口**，但只覆盖少数地图，且 bot 逻辑在服务端之外。

## 2. 非 bot 基座（参考对照）

| 仓库 | 热度 | 说明 | 与本议题关系 |
|---|---|---|---|
| `beyond-aion/aion-server` | ★188 · 2026-12-28 更新 | Java 4.8 社区版，**无 bot** | FayneDre 的上游 |
| `AkaChou/AionEmu` | ★43 · 2026-12-17 | Java 25，Aion 5.8 社区版 | 新一代客户端，暂无 bot 生态 |
| RaGEZONE "Beyond Aion 4.8 with 100+ Playerbots" repack | — | 自述 **"AI playerbots are not yet connected to LLMs"**，Qwen3 4B 只是名称噱头，需 8–24GB VRAM | **不可当 LLM 先例** |

## 3. 三条分支能力对照

| 维度 | Aetherfall | FayneDre | BeyondAionSharp |
|---|---|---|---|
| 语言 | Java | Java 25 | C# (.NET 10) |
| bot 位置 | 服务端内嵌 | 服务端独立模块 | 服务端生成 + 外部 host 代打 |
| 控制面 | 内嵌 HTTP（同源/session 限制） | `bot-commands.txt` + `//bot` + 7790 看板 | 无控制端点（只读看板） |
| 事件入口 | `PlayerBotSocialChat.heard` / `FindGroup.heard` | `BotChat` / `BotRequests` / `BotInbox` | host 进程内有线上事件 |
| 聊天内容 | 模板短语池（activity-chat.tsv） | 模板短语池（chat_{fr,en}.txt） | 模板/未接 LLM |
| 地图覆盖 | 部分（含副本） | 26 开图 + 45 副本 | 7 张图 / 27 档案 |
| 阵营 | 有限（官方未承诺 parity） | Elyos + Asmodians | 仅 Asmodian |
| 一键单机 | ✅ 整合包 + HUB | ✅ launcher | ✅ docker 脚本 |
| LLM | ❌ | ❌ | ❌（协议就绪，LLM 自写） |
