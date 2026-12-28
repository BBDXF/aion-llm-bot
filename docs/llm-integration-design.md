# 可行改进方案：把 LLM 网关接到 Aion PlayerBot 上

对应 `wow/wow-llm-ac-bot-research-summary.md` 的思路：**服务端只留"机制"，协议与业务全部放外部网关**。
这里把 WoW 的 `mod-ale + C++ 桥接 + MCP + Agent` 搬到 Aion 4.8（以 **FayneDre** 为示例基座，Aetherfall 同理）。

## 0. 边界

- 不改游戏服务端玩法逻辑，只在 bot 服务里加**薄出口**和**一个文件入口**。
- 所有可变逻辑（prompt、事件过滤、人设、调用 LLM）在 **Go 网关**（复用 `wow-llm-ac-bot` 的 MCP + Agent 代码）。
- 不追求把 300/1000 个 bot 都接 LLM；默认只对**组队中/被选中**的 bot 启用（同 WoW `llmEnabledBots`）。

## 1. 架构

```
 玩家聊天/组队/交易/击杀/换图
        │  (服务端内钩子)
        ▼
┌───────────────────────────────┐
│  Aion 服务端 (FayneDre 模块)   │
│  - BotEventBridge  ──► 网关   │  事件面（出站，异步队列）
│  - bot-commands.txt ◄── 网关  │  控制面（3s 轮询，已有）
│  - BotChat / BotActivityChat   │  发言落地（已有模板，改为"先网关后回退"）
└───────────────────────────────┘
        ▲                ▲
        │ 控制            │ LLM/工具
        │                │
┌───────┴────────────────┴───────┐
│  Go 网关 (wow-llm-ac-bot 复用)  │
│  - 事件网关 + 门控              │
│  - LLM Agent (multi-agent)      │
│  - MCP Server: bot_say / query  │
│  - 知识库 (Aion 数据库/攻略)     │
└────────────────────────────────┘
```

### 事件面：`BotEventBridge`（新增，服务端内一个类）

在现有钩子处**只做一件事**：把事件丢进一个 `BlockingQueue`，由独立单线程出站到网关 HTTP（或长连接）。
不在游戏线程里同步调 LLM（WoW 文档同样强调这点）。

| 事件 | 挂点（FayneDre） | 载荷 |
|---|---|---|
| 玩家私聊/区聊 | `social/BotChat` 的入站处理 | `{type:"chat", bot, from, channel, text}` |
| 组队邀请/决斗/交易/好友 | `BotRequests` | `{type:"request", kind, bot, from}` |
| 击杀/升级/死亡 | 战斗结算、`BotChat.onBotDied`、level review | `{type:"ambient", kind, bot, ...}` |
| 换图/进副本 | `BotInstances` / 移动 | `{type:"zone", bot, map}` |
| 寻队窗 | `BotRecruiter` | `{type:"findgroup", ...}` |

出站用 **JSON-RPC 2.0 over WebSocket**（或干脆 HTTP POST + 长轮询），与 WoW 设计一致，网关一收到就按 `botId` 唤醒 Agent。

### 控制面：优先复用 `bot-commands.txt`

- 网关把要执行的 `//bot` 命令**追加**到服务器目录的 `bot-commands.txt`（FayneDre 已每 3 秒轮询执行）。
- 覆盖：`//bot populate/create/delete/spawn/despawn/squad/give/speech/note` 等。
- 若用 Aetherfall：放弃其同源 HTTP，改为同样的文件入口，或在 `PlayerBotHttpService` 旁加一个只 listen 127.0.0.1 的 token 鉴权端点（改动小但需编译）。

### 发言落地：`BotChat` / `BotActivityChat` 改成"先网关，超时回退"

- 现状：从 `chat_{fr,en}.txt` / `activity-chat.tsv` 随机挑一句。
- 改法：生成发言时先问网关 `GET /llm/say?bot=..&situation=..`；网关返回则用，**超时（如 800ms）或报错则回退模板池**。
- 这样即使网关挂了，bot 仍然像现在一样说话；开机即用，不阻塞。

## 2. 与 WoW 方案的关键差异处理

1. **没有 Lua 热改** → 承认并绕开：服务端只留 `BotEventBridge` 一处（约几百行 Java），之后所有变更（prompt、过滤阈值、工具、人设）都在 Go 网关，**不需要再编译服务端**。这正是 `thinking.md` 里"通用接口插件，编译一次重复使用"的翻版。
2. **单线程/Lock** → 事件出口必须异步队列；`BotRequests.answer` 是纯函数，适合改成"纯函数 + 可选网关覆盖"。
3. **多条分支** → 只对接 FayneDre 的主线；Aetherfall 作为"一键包"备选。

## 3. MCP 工具表（网关侧，复用 `wow-llm-ac-bot`）

Bot 范围（必带 `botId`）：

| 工具 | 实现 |
|---|---|
| `bot_say(botId, channel, text)` | 写 `bot-commands.txt` 或走 `BotEventBridge` 反向通知 |
| `bot_query_state(botId, query)` | 返回 bot 位置/等级/职业/组队/副本 |
| `bot_query_profile(botId)` | 职业/阵营/等级/性格模板变量 |
| `bot_exec_command(botId, command)` | 追加 `//bot ...` 到 `bot-commands.txt` |
| `list_active_bots()` | 查 `llmEnabledBots` 表 |

全局工具：

| 工具 | 实现 |
|---|---|
| `lookup_item/quest/npc(...)` | 只读 Aion 服务端数据库（`item_templates`、`quest_data` 等） |
| `web_search(query)` | 联网搜索，结果二次总结后才可入游戏 |

## 4. Agent 门控（直接沿用 WoW 文档结论）

- 事件前置过滤：真人搭话必放行；ambient 事件（击杀/换区）按概率 5–10% 才触发。
- 强制 `tool_choice`，提供 `no_action()` 与 `bot_say()` 同权；只信工具结果。
- 内容校验：长度截断、去 Markdown、去出戏话、敏感词、枚举字段服务端复核。
- 硬性冷却：每 bot 自主开口最小间隔，防刷屏。
- prompt 拆"静态人设（可缓存）+ 动态上下文（最小事件）"。

## 5. 分阶段计划

| 阶段 | 内容 | 完成标志 |
|---|---|---|
| 0 | 跑通 FayneDre/Aetherfall 单机；确认 bot 活动、组队、副本 | 能登录，bot 在动 |
| 1 | `BotEventBridge` 出站到本地回声服务；`bot-commands.txt` 可通 | 日志看到事件；`//bot` 命令生效 |
| 2 | 1 个 bot 最小闭环（手动启用）：玩家私聊 → 网关 → 固定回话 | bot 会用固定文本答 |
| 3 | 接 LLM + MCP（`bot_say`/`no_action`/`lookup`） | 问攻略能答，闲聊不刷屏 |
| 4 | 启用范围扩到组队自动开启/关闭；ambient 事件 + 冷却；5–10 bot | 多 bot 并发不互扰 |
| 5（推迟） | 联网搜索、交易深挖、multi-agent 人设、ASR/TTS | — |

## 6. 需要准备的改动清单（粗估）

| 文件 | 改动 |
|---|---|
| `playerbot/BotEventBridge.java`（新） | 队列 + 出站 + 配置开关（约 200–400 行） |
| `social/BotChat.java` | 发言前查网关，超时回退模板 |
| `social/BotRequests.java` | 决策点可选上报网关 |
| `playerbot/BotInbox.java` | 不变（控制面） |
| 服务端配置 | `event-bridge.enabled`、`gateway.url`、`gateway.timeout` |
| Go 网关 | 复用 `wow-llm-ac-bot`：加 `aion` adapter + 事件入口 + MCP 工具 |

## 7. 一句话

**现成能玩：Aetherfall；现成能接网关：FayneDre；要 LLM 只能自己补事件出口和对话替换——没有现成 LLM 先例，也没有 Lua 热改层，这是 Aion 与 WoW 方案当前的全部实质差距。**
