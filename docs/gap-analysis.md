# 现状 vs 需求：差距矩阵与基座选型

需求基线来自 `wow/wow-llm-ac-bot-thinking.md`：一个人的单机网游，服务器里 300 个常驻 bot，玩家能**聊天/交易/下指令/问攻略**，
bot 能按事件自主发言做事，交互能力统一由本地 **MCP Server** 给 **multi-agent** 动态调用，语音后置。

## 1. WoW 方案的 5 个前提 vs Aion 现状

| # | WoW 前提 | Aetherfall | FayneDre | BeyondAionSharp |
|---|---|---|---|---|
| ① | 常驻 bot 像玩家组队打怪 | ✅ 世界 bot + companions，PvE 优先，但官方承认**未达 Playerbots parity** | ✅ ~1000 bot / 26 图 / 45 副本，组队↔副本↔寻队全链路 | ⚠️ companion-seat 仅 27 档案 / 7 图 |
| ② | 控制面可从外部指挥和查询 | ❌ HTTP 仅同源 + session ticket（客户端内嵌专用） | ✅ `bot-commands.txt` 文件轮询 + `//bot` 命令 + 7790 看板 | ⚠️ 只有只读看板，无控制端点 |
| ③ | 事件面（聊天/击杀/换图）可推网关 | ⚠️ 有钩子方法（`heard` 等）但**无现成对外推送**，需自己开出口 | ⚠️ 有 `BotChat`/`BotRequests` 钩子位置，**无对外推送** | ✅ host 进程在内线上事件（但不在服务端） |
| ④ | 协议与钩子可热改 | ❌ 无 mod-ale 式 Lua；脚本加载器只载 `ChatCommand` 类 | ❌ 同左 | ❌ C#，同样无热改 |
| ⑤ | 单机闭环 | ✅ 整合包 + HUB 一键 | ✅ launcher 一键（Java+MySQL 自带） | ✅ docker 一键 |

**结论**：①②③⑤ 在 FayneDre 上基本齐备（③ 需自己加出口，成本不高）；④ 是三条分支共同的硬缺口——**没有热改层**。

## 2. 与 WoW 方案的逐项差异

| 维度 | WoW（wow-llm-ac-bot） | Aion 最佳现状（FayneDre） | 差距性质 |
|---|---|---|---|
| 热改层 | mod-ale（Lua，`.reload ale`） | 无；改逻辑需改 Java + 重新编译 | **硬缺口**，需自建事件层/接受重编译 |
| 外部事件推送 | C++ 桥接 WebSocket/JSON-RPC | 无现成；可加 `BotEventBridge` 出站 | 需自己写（规模小） |
| 外部控制面 | SOAP `.playerbots exec/inspect` | `bot-commands.txt`（3s 轮询）+ `//bot` | 现成，够用 |
| HTTP 控制面 | 无（SOAP） | Aetherfall 仅同源；FayneDre 7790 只读 | 需放宽或旁路 |
| 聊天/决策内容 | LLM（Agent + MCP） | 模板短语池（chat_{fr,en}.txt） | 需替换为"先查网关，超时回退短语" |
| 寻路/地图数据 | 社区 2.3G 裁剪包 | 服务端内建 navmesh（26 图 + 45 副本） | **Aion 更省心**，无需自己提取 |
| 编译负担 | C++ 模块编译很重（核心痛点） | Java/C#，编译比 AC 轻；但无热改仍要重编译 | 中等 |
| 交易/组队交互 | `PLAYER_EVENT_ON_CAN_INIT_TRADE` 等 | `BotRequests.answer()` 统一决策函数 | **Aion 结构更干净** |
| 攻略/物品/材料查询 | 直连 `acore_world` 数据库 | N/A（自己接数据源即可） | 与 WoW 同 |
| 多 bot 规模 | 300 | 1000+（FayneDre 已可达） | **Aion 更强** |
| 语言/人设 | 模板化 prompt | 无 | 需新建，属 gateway 工作 |

## 3. 基座选型建议

| 你最看重 | 选这个 | 理由 |
|---|---|---|
| **开箱即用 + 下副本 + 单机一键** | `Aetherfall` repack | 整合包最完整、更新最勤（v0.98.25, 12-27） |
| **外部网关驱动、控制面最顺** | `FayneDre/aion-server-playerbots` | `bot-commands.txt` + `//bot` + 模块化 bot + 1000 bot / 双阵营 |
| **纯协议端口、想自己写全部逻辑** | `BeyondAionSharp` companion-seat | 协议最清晰，但覆盖面最窄，且逻辑必须在外部 host |

**推荐**：以 **FayneDre** 为基座（控制面/module 结构最好），把 Aetherfall 的 companion 体验作为参考补齐；
若追求"今天就能玩"，先用 **Aetherfall** 整合包跑起来。

## 4. 关键风险

1. **无热改** → 每次改聊天/决策逻辑都要重编译并重启（冷加载的 `features.properties` 全员需重启）。缓解：把**所有可变逻辑放到外部网关**，服务端只留一层薄出口 + `bot-commands.txt` 入口。
2. **单线程/锁敏感** → Aion 服务端也有主 tick；事件出口必须是异步队列，不能同步等 LLM。
3. **私服合规与客户端来源**：Aion 4.8 NA 客户端在 archive.org 归档，需要 Beyond Aion 的 `version.dll`；整合包亦含客户端，分发时注意版权。
4. **阵营/地图覆盖**：Aetherfall 未承诺 parity，BeyondAionSharp 仅 Asmodian；若做对外发布要说明。
5. **无 LLM 先例**：网上带 "LLM/Qwen" 字样的 repack 实际未接入，不能当作可行性背书。
