# Aion LLM Bot 调研与设计

对标仓库：[BBDXF/wow-llm-ac-bot](https://github.com/BBDXF/wow-llm-ac-bot)（AzerothCore + mod-playerbots + Go LLM 网关 + MCP + LLM Agent）。

本仓库只做调查、对比与设计，不含业务代码，也不修改任何游戏服务端。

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
| [wow/wow-llm-ac-bot-thinking.md](wow/wow-llm-ac-bot-thinking.md) | WoW 项目原始目标原文（`thinking.md`） |
| [wow/wow-llm-ac-bot-research-summary.md](wow/wow-llm-ac-bot-research-summary.md) | WoW 方案完整设计（阶段 0–5、MCP、桥接模块） |

## 证据口径

- 所有 GitHub 星数/更新时间取自 2026-12-27~28 的 GitHub API。
- `Aetherfall` 取 `4.8` 分支；`FayneDre` 取 `main`；`BeyondAionSharp` 取 `main`。
- 文档描述不依赖 "传闻"，每条结论都尽量附上仓库路径，便于复核。
