# Aion LLM Bot 调研与设计

对标仓库：[BBDXF/wow-llm-ac-bot](https://github.com/BBDXF/wow-llm-ac-bot)（AzerothCore + mod-playerbots + Go LLM 网关 + MCP + LLM Agent）。

本仓库含调查/设计文档，以及"最小改动复用"实现：`server/`（对上游服务端的补丁）、`gateway/`（Go 网关）、`docker/`（单容器镜像）、`.github/`（CI）。上游服务端仓库本身不被 fork 或改写，CI 检出后 `git apply` 补丁。

## 一句话结论

Aion 4.8 的 PlayerBot 生态已经**成熟到可以复刻 Wow 效果**：存在三条互不相同的服务端内嵌假玩家分支（Java 两条 + C# 一条），
其中 `Aetherfall` 与 `FayneDre/aion-server-playerbots` 都带控制面、事件钩子和单机一键安装，是 WoW 方案的直接基座。

但需要诚实标出的缺口有三项，三者都需要自己补，现成的都没有：

1. **没有现成 LLM 集成**（RaGEZONE 的 "Beyond Aion 4.8 with 100+ Playerbots" repack 只是把 Qwen3 写进了标题，未真正接入）。
2. **没有 mod-ale 式的 Lua 热改层**。Aion（Java/C#）的脚本加载器只加载 `ChatCommand`/handler 类，不支持热重载业务逻辑；改聊天/决策逻辑必须改 Java 源码并重新编译。
3. **覆盖范围未达到 WoW Playerbots 对等**：Aetherfall 官方自称 "not yet a complete replacement for AzerothCore Playerbots"；BeyondAionSharp 的 companion 只覆盖 27 个档案 / 部分地图。

## 文档索引

| 文档 | 内容 |
|---|---|
| [docs/aion-ecosystem.md](docs/aion-ecosystem.md) | Aion PlayerBot 三条分支 + 非 bot 基座的横向调查，含证据路径与可信度 |
| [docs/gap-analysis.md](docs/gap-analysis.md) | 现状 vs 需求差距矩阵（5 个 WoW 前提逐项）+ 基座选型建议 |
| [docs/llm-integration-design.md](docs/llm-integration-design.md) | 可行改进方案：事件面 / 控制面 / LLM 对话 / MCP / 分阶段计划 |
| [docs/llm-integration-implementation.md](docs/llm-integration-implementation.md) | 已落地实现：Java 补丁 / 网关 Aion 接入 / 容器 / CI、验证证据与已知限制 |
| [docs/aion73-source-investigation.md](docs/aion73-source-investigation.md) | 本地 Aion 7.3 端溯源：身份核验 / GG_Robot 内置 bot / 源码检索结论（基座=99MaxAE 7.3） / 接入路径 |
| [docs/aion73-bot-plugin.md](docs/aion73-bot-plugin.md) | 99MaxAE 7.3 基座上的 LLM 聊天桥 bot 插件实现：文件清单 / 事件契约 / 启用步骤 / 验证状态 |
| [docs/aion73-bot-battle-ai-spec.md](docs/aion73-bot-battle-ai-spec.md) | bot 完整战斗 AI 实现规格：跟随 / 组队 / 寻敌 / 技能 / 喝药 + 基座已核验 API |
| [wow/wow-llm-ac-bot-thinking.md](wow/wow-llm-ac-bot-thinking.md) | WoW 项目原始目标原文（`thinking.md`） |
| [wow/wow-llm-ac-bot-research-summary.md](wow/wow-llm-ac-bot-research-summary.md) | WoW 方案完整设计（阶段 0–5、MCP、桥接模块） |

## 快速开始（实现）

镜像由 CI 构建并推送到 `ghcr.io/bbdxf/aion-llm-bot:edge`（上游 `FayneDre/aion-server-playerbots@main` + `server/patch/aion-llm-bridge.patch` + `gateway/`）。

```bash
export AION_LLM_API_KEY=sk-...
export AION_LLM_WEBUI_PASSWORD=change-me
export REALM_ADDRESS=192.168.1.10       # Aion 客户端要连的宿主机 IP
docker compose -f docker/docker-compose.yml up -d
```

- 容器：MySQL 8 + 一个 `aion` 容器，内含 chat(10241) → login(2106) → LLM 网关(:8790，仪表盘 8789) → game(7777)；bot 网页 7790。
- 版本：服务端是 `FayneDre/aion-server-playerbots@main`（Aion 4.8，JDK 25，写文档时 `2b509de`）；**客户端用 Aion 4.8 NA + Beyond Aion 的 `version.dll`**（放 `bin32`/`bin64`），详见实现文档“版本搭配”。
- 游戏服打开 `gameserver.playerbot.llm.enable`，事件 POST 到 `http://gateway:8790/aion/events`；网关不可用时 bot 退回词库原句。
- 常用开关：`AION_LLM_MODEL`、`AION_LLM_BASE_URL`、`AION_LLM_REQUIRE_CJK=false`（允许英文玩家发言）、`AION_LLM_ALLOW_BEHAVIOR=true`（允许模型改 `roam`/`stay`，写 `bot-commands.txt`）、`AION_PLAYERBOT_POPULATE`。
- 细节、配置键、被裁剪的 WoW 专属能力见 [docs/llm-integration-implementation.md](docs/llm-integration-implementation.md)。

## Aion 7.3 并行实现（本地 7.3 端）

除上面的 4.8 主线外，仓库还带一条**本地 7.3 端**的并行实现：在 `99MaxAE 7.3` 基座
（gitee `joseph021/AION-99MaxAE-7.x`，钉住 `abbadfe`）上自建 headless bot + 聊天桥 +
完整战斗 AI，代码以**补丁**形式入库，由 CI 检出基座后 `git apply` 构建。

- 补丁：`server/patch/aion-73-llm-bot.patch`（`AL-Game` 新增 `playerbot/`：`social/BotEventBridge`(JDK8 HTTP 桥) + `BotChat` + `BotSpawner`，以及 `battle/` 战斗 AI：`BotMove/BotCombat/BotGroup/BotBattleController`；钩子 chat 包 / Config / GameServer）。
- CI：`.github/workflows/build.yml` 的 `build73` job——匿名 `git clone` gitee `joseph021/AION-99MaxAE-7.x` 并钉到 `abbadfe`（`actions/checkout` 只认 GitHub 仓库，所以不用它）→ `git apply` → Temurin 8 + 自带 Ant `dist` → 校验 jar 含 `playerbot/(battle|social)/Bot` → 上传 `Server/AL-Game`。
- 本机复现：`export JAVA_HOME=/home/andy/.local/jdk8/jdk8u514-b01; cd <99MaxAE clone> && git apply server/patch/aion-73-llm-bot.patch && sh AL-Tools/Ant/bin/ant -f AL-Game/build.xml dist`。
- 设计/事件契约/启用步骤见 [docs/aion73-bot-plugin.md](docs/aion73-bot-plugin.md) 与 [docs/aion73-bot-battle-ai-spec.md](docs/aion73-bot-battle-ai-spec.md)。

## 证据口径

- 所有 GitHub 星数/更新时间取自 2026-12-27~28 的 GitHub API。
- `Aetherfall` 取 `4.8` 分支；`FayneDre` 取 `main`；`BeyondAionSharp` 取 `main`。
- 文档描述不依赖 "传闻"，每条结论都尽量附上仓库路径，便于复核。
