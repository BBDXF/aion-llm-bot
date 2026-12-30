# Bot 战斗 AI 实现规格（99MaxAE 7.3 基座）

目标：在 `/tmp/opencode/aion99` 基座（Ant + Temurin 8）上实现**完整战斗 AI**——
headless bot 能**跟随玩家、进玩家队伍、寻敌普攻、按职业放技能、低血喝药**。

基座路径均相对 `/tmp/opencode/aion99/AL-Game/src/com/aionemu/gameserver/`。

## 已核验可用的基座 API（实现必须只用这些）
- 移动：`bot.getMoveController().setMovementMask((byte)mask)`、`.setNewDirection(x,y,z,(byte)h)`，
  `((CreatureController)bot.getController()).onStartMove()`，
  落后 `World.getInstance().updatePosition(bot,x,y,z,(byte)h)`。
- 目标：`bot.setTarget(creature)` / `bot.getTarget()`；`bot.getKnownList().doOnAllNpcs(Visitor<Npc>)` 遍历邻近 Npc；
  `creature.isEnemy(other)`、`creature.canAttack()`。
- 攻击：`((CreatureController)bot.getController()).attackTarget(target, attackNo, time, type)`。
- 技能：`SkillEngine.getInstance().getSkillFor(bot, skillId, target)`，然后 `skill.useSkill()`。
- 组队：`PlayerGroupService.createGroup(leader)`、`PlayerGroupService.addPlayerToGroup(group, invited)`、
  `bot.getPlayerGroup2()`、`group.getLeaderObject()`。
- 状态：`bot.getLifeStats().getCurrentHp()/getMaxHp()`、`bot.isSpawned()`、`bot.getLifeStats().isAlreadyDead()`。

## 新增文件（`playerbot/battle/` 包）
1. `BotMove.java` — 静态 `moveTo(Creature, float x, float y, float z)`：设方向 + `onStartMove`，
   距离 >30 则 `World.updatePosition`。参考反编译 `moveRobotPlayer`。
2. `BotCombat.java` — 静态 `pickTarget(Player bot)`：优先用 bot 目标（若敌）；否则 `doOnAllNpcs`
   找最近 `isEnemy && canAttack` 的 Npc；`attackTarget` 普攻；`useSkill` 放一个职业技能。
3. `BotGroup.java` — 静态 `ensureGroup(Player bot, Player leader)`：若 leader 有组则 `addPlayerToGroup`，
   否则 `createGroup`。
4. `BotBattleController.java` — 每 1s tick（`ThreadPoolManager.scheduleAtFixedRate`）：
   - 没目标/脱战 → 跟随组队 leader（`BotMove.moveTo`）
   - 有目标 → `BotCombat`（普攻 + 技能）
   - HP < 40% → 喝红药（可用背包药或用 `useSkill` 恢复类，或简化：日志提示）
   提供 `start(Player)/stop(Player)`，注册到静态 `ConcurrentHashMap<objId, Future<?>>`。

## 钩子改动
- `playerbot/BotSpawner.java`：`spawn` 成功后 `BotBattleController.start(bot)`；`despawn/shutdown` 调 `stop`。
- `configs/main/PlayerBotConfig.java` + `config/main/playerbot.properties`：加
  `gameserver.playerbot.ai.enable`（默认 false）。

## 硬性约束
- JDK 8：无 `java.net.http`；SLF4J `log.info/warn` 每行最多 **2 个 `{}`** 占位（第 3 个必须手动拼接）。
- 只新增 `playerbot/*` 文件 + 上面 3 处小钩子；不改基座其他逻辑。
- 全部用 tab 缩进，文件头带 Aion-Lightning GPL 头注释。
- 编译验证：`export JAVA_HOME=/home/andy/.local/jdk8/jdk8u514-b01; export PATH="$JAVA_HOME/bin:$PATH";
  cd /tmp/opencode/aion99 && sh AL-Tools/Ant/bin/ant -f AL-Game/build.xml compile` 必须 BUILD SUCCESSFUL。
