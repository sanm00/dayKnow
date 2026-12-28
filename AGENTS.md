# DayKnow development

[简体中文](AGENTS.zh.md) | **English**

Use Go 1.25 or newer. Run `make check build` before delivery. Use a temporary DAYKNOW_HOME for manual tests. Keep the SDK independent of terminal and MCP packages. Do not expose approval, deletion or outbound authorization through agent tools. Never send real notes in tests. Update both READMEs when changing the public workflow.

Use local DayKnow retrieval. Save only specific knowledge explicitly identified as useful or requested by the user. Keep owner=user for delegated writes. Use owner=agent only on explicit request. Use default for shared knowledge and verify project bindings before writing project notes. Ask before creating spaces. See [the agent workflow](skills/dayknow/SKILL.md).
