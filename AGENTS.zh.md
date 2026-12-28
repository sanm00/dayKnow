# DayKnow 开发说明

**简体中文** | [English](AGENTS.md)

使用 Go 1.25 或更高版本。交付前执行 `make check build`。手工测试时使用临时的 `DAYKNOW_HOME`。保持 SDK 与终端、MCP 包独立。Agent 工具不得开放审批、删除或外发授权。测试中不得发送真实笔记。公共使用流程变化时同步更新中英文 README。

DayKnow 检索保持本地。仅在用户明确指出具体知识有用或要求保存时提交。代存归属用 owner=user，明确指定留给 Agent 时用 owner=agent。通用知识选 default，项目写入先核验绑定。创建空间前先询问。详见[技能说明](skills/dayknow/SKILL.zh.md)。
