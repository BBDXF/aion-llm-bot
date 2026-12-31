# Aion LLM Bot

把 [BBDXF/wow-llm-ac-bot](https://github.com/BBDXF/wow-llm-ac-bot) 的 **Go LLM 网关** 接到 Aion 服务端上，分两条线维护：

| | **4.8 主线**（本分支） | **7.3 并行线**（分支 `feat/aion73-source-local-path`） |
|---|---|---|
| 服务端基座 | `FayneDre/aion-server-playerbots@main`（Aion 4.8，自带 playerbot） | 99MaxAE 7.3 基座（gitee `joseph021/AION-99MaxAE-7.x@abbadfe`，无 playerbot，靠补丁自建） |
| 服务端代码 | CI 检出上游后 `git apply server/patch/aion-llm-bridge.patch` | CI 检出基座后 `git apply server/patch/aion-73-llm-bot.patch`（headless bot + 聊天桥 + 战斗 AI） |
| 运行环境 | JDK 25（Temurin）+ Maven | JDK 8（Temurin）+ Ant |
| 客户端 | Aion 4.8 NA + Beyond Aion `version.dll` | Aion 7.3 国服客户端（99Max 登录补丁） |
| 镜像 | `ghcr.io/bbdxf/aion-llm-bot:edge`（**已可用**） | `ghcr.io/bbdxf/aion-llm-bot:edge-aion73`（**已可用**） |
| bot 能力 | 上游 bot 词库 + LLM 改写；`//bot` 指令池 | 自建 bot：只接 LLM 聊天与基础战斗 AI |
| 事件 | 玩家聊天（say/shout/whisper）+ bot 词库句改写 | 玩家聊天（say/shout/whisper）→ 网关 → bot 回复 |

两条线共用同一个 Go 网关 `gateway/`（事件契约 `POST /aion/events`：`bot.event.player_chat`），不 fork 上游。

## 快速开始（4.8 主线）

```bash
export AION_LLM_API_KEY=sk-...
export AION_LLM_WEBUI_PASSWORD=change-me
export REALM_ADDRESS=192.168.1.10       # Aion 客户端要连的宿主机 IP
docker compose -f docker/docker-compose.yml up -d
```

- 容器：MySQL 8 + 一个 `aion` 容器，chat(10241) → login(2106) → LLM 网关(:8790，仪表盘 8789) → game(7777)；bot 网页 7790。
- 客户端：**Aion 4.8 NA** 客户端 + Beyond Aion 的 `version.dll`（放 `bin32`/`bin64`）。
- 开关：`AION_LLM_MODEL`、`AION_LLM_BASE_URL`、`AION_LLM_REQUIRE_CJK=false`（允许英文）、`AION_LLM_ALLOW_BEHAVIOR=true`（`roam`/`stay` 写 `bot-commands.txt`）、`AION_PLAYERBOT_POPULATE`。
- 细节见 [docs/llm-integration-implementation.md](docs/llm-integration-implementation.md)。

## 7.3 线（独立分支）

文档、补丁、镜像与 compose 都在 `feat/aion73-source-local-path`：`docs/aion73-bot-plugin.md`、`docs/aion73-bot-battle-ai-spec.md`、`docs/aion73-source-investigation.md`、`docker/Dockerfile.aion73`、`docker/docker-compose.aion73.yml`。不并入本分支。

```bash
export AION_LLM_API_KEY=sk-...
export REALM_ADDRESS=192.168.1.10       # Aion 7.3 客户端要连的宿主机 IP
docker compose -f docker/docker-compose.aion73.yml up -d   # 需在 7.3 分支上
```

## 文档

| 文档 | 内容 |
|---|---|
| [docs/aion-ecosystem.md](docs/aion-ecosystem.md) | Aion PlayerBot 三条分支横向调查 |
| [docs/gap-analysis.md](docs/gap-analysis.md) | 现状 vs 需求差距矩阵 + 基座选型 |
| [docs/llm-integration-design.md](docs/llm-integration-design.md) | 设计方案：事件面 / 控制面 / LLM 对话 / MCP / 分阶段计划 |
| [docs/llm-integration-implementation.md](docs/llm-integration-implementation.md) | 4.8 已落地实现：补丁 / 网关 / 容器 / CI / 版本搭配 / 限制 |
| [wow/](wow/) | WoW 原项目目标与设计（`thinking.md`、完整方案） |

## 证据口径

- GitHub 星数/更新时间取自 2026-12-27~28 的 GitHub API；`Aetherfall` 取 `4.8`，`FayneDre` 取 `main`，`BeyondAionSharp` 取 `main`。
- 结论尽量附仓库路径便于复核；无法本地验证的（如镜像运行、真实客户端连服）会明确标出。
