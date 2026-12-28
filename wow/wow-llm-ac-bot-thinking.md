---
title: "Wow_LLM_AC_BOT"
contentFormat: "tiptap-json"
created: 2026-12-21 07:27:17
updated: 2026-12-21 08:20:16
---
# Reference

[https://github.com/mod-playerbots/azerothcore-wotlk/tree/Playerbot](https://github.com/mod-playerbots/azerothcore-wotlk/tree/Playerbot)

[https://github.com/mod-playerbots/mod-playerbots](https://github.com/mod-playerbots/mod-playerbots)

该模块主要强调以下关键功能，并在这些领域实施了改进：

-   **世界中的机器人（随机机器人）：** 我们增强了随机机器人的行为，使它们更接近真实玩家的表现，从而创建了更真实的玩家服务器环境。

-   **团队副本中的机器人：** 我们赋予机器人征服具有挑战性的团队副本内容的能力，通过为各种Boss实施特定策略，使团队副本更加吸引人。此外，我们增强了机器人在DPS、治疗和坦克等各种角色中的能力，确保它们有效地为团队的成功做出贡献。

-   **战场中的机器人：** 机器人现在能够与真实玩家一起积极参与战场，为这些PvP场景增添了深度和刺激。

-   **与机器人的交互：** 我们改进了真实玩家和机器人之间的交互，使玩家能够在与机器人伙伴合作时完成任务并升级多个角色。

-   **玩家进阶路径：** 我们设计了一个改进的玩家进阶路径，辅以机器人，为玩家提供了一种替代且引人入胜的游戏体验。

-   **稳定性：** 我们的努力主要集中在增强使用Playerbots模块时AzerothCore的整体稳定性。这些改进旨在防止服务器崩溃，并确保所有用户都能获得更流畅的体验。

-   **配置：** 我们引入了一系列可配置的选项，以满足不同需求的玩家，从而提供更个性化的体验。

[https://github.com/liyunfan1223/unbot-addon](https://github.com/liyunfan1223/unbot-addon)

一个基于 UnBot 插件修改的机器人控制插件，作为 AzerothCore 机器人模组的配套插件，方便玩家控制机器人。

目前仅对中文客户端有较好支持。

安装方式：将 UnBot 和 YssBossLoot 放至 Interface/AddOns/ 目录下

```bash
git clone https://github.com/mod-playerbots/azerothcore-wotlk.git --branch=Playerbot
cd azerothcore-wotlk/modules
git clone https://github.com/mod-playerbots/mod-playerbots.git --branch=master
```

# Target

基于 Wow AC + playerbots的基础玩法上，添加LLM交互功能。通过语音/文字聊天，可以与Bot产生类似真人互动的体验。

> 场景化：开启服务后，服务器里出现了300个机器人，除了常规的playerbots功能外，我与对方聊天，他可以根据LLM agent动态生成的提示词，回答我的聊天，交易，切换bot指令，甚至直接回答我的攻略问题：任务如何做，材料出在哪里，帮我打怪... 最终让一个人的网游单机能体会到早期聊天打怪的team体验。
>
> 这些LLM Bot还会根据他们的events通过AI自己决定，是否说一些有趣的话，或者送做一些行为。
>
> 最后的外置team聊天软件，还能通过ASR/TTS方式，实现类似真人聊天的体验。让一个人不再孤单。

-   配置服务器，预定义bot数量，LLM Bot数量，默认只支持组队中/选中交互的机器人提供LLM支持。

-   LLM后端可以自定义，提示词可以append. (LLM Bot提示词需要根据机器人角色，配合模板自动生成)

-   每个机器人都提供任务攻略查询，物品查询，材料查询等功能。

-   机器人交互能力都通过本地MCP Server提供接口，然后提供LLM Agent动态调用和交互。（multi-agent role）

-   增强：提供本地TTS和ASR能力，可以通过语音调用LLM能力与LLM Bot进行交互。

已知问题：

-   AC module都需要改动代码然后编译进入，很麻烦。

    -   可以编写一个通用接口插件，将需要的能力发送出来，决策通过自定义的gateway进行，编译一次，重复使用

    -   **借用已有的docker 和CI，通过github编译**

-   wow 335 默认地图通过转换工具提取后11G，太大，内存需求太高

    -   优化服务加载参数，减少不必要的加载

    -   优化地图生成参数，去掉不需要的mmap

    -   **借助现有的docker image里的地图，他们只有2.3G**

-   如何分发

    -   docker image + client

-   内存OOM

    -   放到docker中，限制CPU和内存占用不超过60%

# 诉求与想法

-   LLM Bot和外置team语音聊天是这个项目的核心

-   AC编译时个非常繁重的工作，需要想办法减轻或者避免

    -   如何新增mod_gateway但是不频繁编译？

    -   AC用的地图文件怎么获取正规而且体积小？

-   本地化的TTS和ASR还没确定方案，不过优先级不高，暂时推迟.
