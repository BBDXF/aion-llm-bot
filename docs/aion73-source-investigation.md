# Aion 7.3 本地端源码溯源与接入路径

> 调查时间：2026-12-30。目标：核对本地 `F:\Games\AION1\Aion8.4` 这套"7.3 端"能否接入本仓库的 LLM 网关（`gateway/`），以及有没有对应该端的公开 Java 源码可作补丁目标。
> 结论先行：**7.3 的专有机器人层源码不存在公开渠道**，但**基座源码已定位并拉到本地**（99MaxAE 7.3），聊天事件钩子可在基座源码上补丁实现。

---

## 0. 本地端身份核验（已确认）

`F:\Games\AION1\Aion8.4` 目录名虽写 "Aion8.4"，实为 **Aion Lightning / Archsoft 血统的 7.3 整合包**（闭源，中文社区出品）。证据：

| 证据 | 位置 |
|---|---|
| `gameserver.version = 7.3`、`gameserver.country.code = 5`（CN） | `Aion8.4/Game/config/main/gameserver.properties` |
| `gameserver.lang = enu`、`gameserver.language = cn` | 同上 |
| 单库 `aion_dbs_73`（132 张表，含 `web_*` 商城表） | `Aion8.4/aion_dbs_73.sql` |
| `Game/libs/AS-Game.jar`（Java 8，2024-03-28 构建），含 `com.aionemu.gameserver.archsoft.*` 与 `CC.GG_Robot.*` | jar 内清单 |
| `Chat/libs/AL-Chat.jar`（Aion Lightning 血统标志） | jar 内清单 |
| 客户端 `aion6/` = 7.3 国服（`chs`、`-cc:5`、`AIONClnt.err` 原路径 `D:\Aion8.3\AION554`） | 登录器 bat / err |

> `Aion8.4/Game/config/info.txt` 写 `4.8 / 4.8.0.11`，与 `gameserver.properties` 的 `7.3` 矛盾——这是整合包改名残留，以 `gameserver.properties` 和 jar 内类为准。

## 1. 本地内置"假玩家"系统：`GG_Robot`

`AS-Game.jar` 自带一套完整的**服务端生成 bot** 系统，与本仓库所需的"常驻 bot + 外部控制"接缝高度相关：

| 组件 | 说明 | 证据（jar 内路径） |
|---|---|---|
| `GG_RobotService` | 启动一个 **`ServerSocket` 控制通道**，`solveClientMessage(robotId, accountId, message...)` 解析外部命令，调 `createRobotPlayer` | `com/aionemu/gameserver/CC/GG_Robot/GG_RobotService*.class` |
| `robotplayer` 子包 | `RobotPlayerService`、`RobotPlayerEvent`、`RobotPlayerEnterWorldService`、`RobotPlayerLeaveWorldService`、`RobotPlayerHandlerTask` | `.../CC/GG_Robot/robotplayer/*.class` |
| `RobotPlayerData` | 角色建档（21 套外观/装备预设），`getRobotInitDataFor(race, level)` | `com/aionemu/gameserver/dataholders/RobotPlayerData*.class` |
| 静态数据 | `data/static_data/robot/robot.xml`（176 机器人）、`robot_player/robot_player_data.xml`（21 套角色）、`robot_appearance_data.xml` | 已解包核实 |
| 技能/行为 | `data/static_data/robot/*`、`config/main/GG_RobotSkills.properties`（各职业技能轮换） | 同上 |
| 启动 | `GameServer.class` 在 `startServers()` 中触发 `GG_RobotService` | 已核实 |

`GG_RobotService$Handler` 读取 socket → 按行解析 → 调 `solveClientMessage`，`ServerSocket` 具体端口未在字符串常量中直接暴露（可能来自 config 或常量），**需反编译确认端口**。

## 2. 源码溯源结论（网络核实）

### 2.1 专有层 `GG_Robot` / `archsoft`：**无公开源码**

GitHub 全索引（gh_grep）、gitee、gitcode、CSDN、cnblogs、藏宝湾、RaGEZONE、elitepvpers 全部检索，以下标志**零命中**：

`GG_Robot`、`GG_RobotService`、`RobotPlayerData`、`solveClientMessage`、`RobotPlayerEvent`、`RobotPlayerService`、`robot_player_data`、`archsoft`、`archsoft.custom`、`RvRInvansion`、`NewPlayerZone`、`PlayerRaceManager`、`NewbiePVP`

这些类**只以编译好的 jar 二进制流传**，源码由打包方（AcTeam / aionchs 公服）闭源持有。

### 2.2 基座源码：**已定位并拉到本地**

- 仓库：`gitee.com/joseph021/AION-99MaxAE-7.x`（"AION 7.3 传说时代"，AGPL-3.0）
- clone：`git clone https://gitee.com/joseph021/AION-99MaxAE-7.x.git`（本机已放 `/tmp/opencode/aion99`，837MB / 7060 文件）
- 血缘匹配证据：`gameserver.country.code = 5`、库名 `aion_dbs_73`、包结构 `com.aionemu.gameserver.*`（Aion-Lightning 血统）、`data/static_data/robot/robot.xml` + `RobotData.java`。

> ⚠️ **版本差异**：基座 `gameserver.version = 7.2.0.0`，不是 7.3。7.2/7.3 为同族微调，不影响本项目判断。

### 2.3 血缘比对（本地直接核实，非转述）

| 检查项 | 基座 99MaxAE 7.3 | 本地 AS-Game.jar | 结论 |
|---|---|---|---|
| `GG_Robot` / `archsoft` / `solveClientMessage` | **无**（grep 空） | 有 | 基座不含专有层 |
| `RobotData.java` / `robot.xml` | 有 | 有 | 同族坐骑模板 |
| `CM_CHAT_MESSAGE_PUBLIC` / `WHISPER` / `SM_MESSAGE` / `PlayerChatService` | 有 | 有（同签名） | **聊天事件钩子齐全** |
| playerbot 系统 | 无（grep 空） | 无 | 两都无，需自建 bot 决策 |

**关键区分**：基座里的 `robot.xml`/`RobotData` 是**坐骑（mount）**功能；本地的 `GG_Robot`/`RobotPlayerData`/`robot_player_data.xml` 是**假玩家 bot**，属打包方**自加层**，源码不可得。

## 3. 接入路径评估

### 3.1 仓库现有目标（4.8，方案 A）

本仓库面向 `FayneDre/aion-server-playerbots`（4.8，Java 25）。补丁 `server/patch/aion-llm-bridge.patch` 挂的是**同名 4 个聊天类**：
`CM_CHAT_MESSAGE_PUBLIC`、`CM_CHAT_MESSAGE_WHISPER`、`PlayerBotService`、`BotChat`。这条路走 4.8 客户端，需另配。

### 3.2 用基座 99MaxAE 7.3 重编译（方案 B，本次新增）

- 聊天事件钩子（`CM_CHAT_MESSAGE_*` → 推网关）在基座源码里，**可编译补丁**。
- 机器人说话/控制逻辑在 jar 专有层，源码不可得 → 二选一：
  - **反编译 jar**（CFR / Fernflower），把 `GG_Robot` 的 `message`/`RobotPlayerEvent` 说话路径逆向出来，接上事件桥；或
  - **在基座上另起一套 bot**（复用现有 `Player` 无 socket 模型，参考仓库 `playerbot/` 思路），放弃 jar 的 `GG_Robot`。
- 网关 `gateway/`（Go）**零改动可复用**：`/aion/events` 事件入口与 bot 版本无关，已在本机 `go build` + `go test ./...` 全部通过。

### 3.3 本机环境能力（Linux，已核实）

| 能力 | 状态 |
|---|---|
| Docker 守护进程 | ❌ 无；但 **podman rootless 可用**（newuidmap/subuid 齐备） |
| Go 1.27.5 | ✅ 网关本地构建 + 全部单测通过 |
| JDK | ✅ 已装 Adoptium Temurin 8（`/home/andy/.local/jdk8`），基座构建可用 |
| Ant | ✅ 基座自带 `AL-Tools/Ant`（1.9.14），无需单独装 |
| Maven | ❌ 基座是 **Ant 构建**（`build.xml`，非 Maven）；仓库 4.8 才需要 Maven |

## 4. 编译基座验证结果（2026-12-30 实测通过）

在 `/tmp/opencode/aion99`（99MaxAE 7.3 基座）用 Temurin 8 + 自带 Ant 构建：

| 模块 | 结果 | 产物 |
|---|---|---|
| `AL-Game`（GS） | ✅ **BUILD SUCCESSFUL**（2679 源文件，10s） | `/tmp/opencode/Server/AL-Game/libs/99MaxAE-Game-7.3.jar` |
| `AL-Login`（LS） | ✅ BUILD SUCCESSFUL | `/tmp/opencode/Server/AL-Login/...` |
| `AL-Chat`（CS） | ✅ BUILD SUCCESSFUL | `/tmp/opencode/Server/AL-Chat/...` |

- 构建命令：`export JAVA_HOME=/home/andy/.local/jdk8/jdk8u514-b01; sh AL-Tools/Ant/bin/ant -f AL-Game/build.xml dist`（Login/Chat 同理）。
- **聊天钩子类已确认在产物 jar 内**：`CM_CHAT_MESSAGE_PUBLIC`、`CM_CHAT_MESSAGE_WHISPER`、`SM_MESSAGE`、`PlayerChatService` 全部编译进 `99MaxAE-Game-7.3.jar`。
- 内置 jar 版本标签：Game 7.3、Login/Chat 5.8（99MaxAE 内部 5.8/7.3 混编，`gameserver.version=7.2.0.0`）。

> **结论**：99MaxAE 7.3 基座在本机可完整编译，聊天事件钩子齐全 → **"7.3 端 + 网关"的可编译补丁目标成立**。

## 5. 下一步（按可行度排序）

1. ✅ **编译基座验证**（已完成，见上）。
2. **补丁改写**：把仓库 4.8 补丁比对着改写成面向 99MaxAE 基座的 7.3 版——挂同名 4 个聊天类 + 一个出站事件桥（往 `http://<host>:8790/aion/events` POST）。可在 `/tmp/opencode/aion99` 上直接迭代编译测试。
3. **反编译 jar**（Windows 侧）：确认 `GG_Robot` 说话路径 + `ServerSocket` 端口，为接 bot 决策做准备。

## 参考

- 基座：`gitee.com/joseph021/AION-99MaxAE-7.x`（AGPL-3.0）
- 溯源依据：RaGEZONE "aion8.4 JAVA"（2024-03-28）、"Aion public server advice"；藏宝湾 8.4 陪玩机器人帖
- 本仓库网关设计：`docs/llm-integration-implementation.md`、`gateway/internal/aionevents/`
