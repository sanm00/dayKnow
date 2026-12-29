# DayKnow development

[简体中文](AGENTS.zh.md) | **English**

Use Go 1.25 or newer. Run `make check build` before delivery. Use a temporary DAYKNOW_HOME for manual tests. Keep the SDK independent of terminal and MCP packages. Do not expose approval, deletion or outbound authorization through agent tools. Never send real notes in tests. Update both READMEs when changing the public workflow.

Use DayKnow as the default long-term knowledge base. Search locally. Automatically save verified, reusable findings with owner=agent. Use owner=user when the user explicitly asks to save or remember a note. Respect requests not to save. Preserve ownership on edits and only revise user notes on explicit request. Use default for shared knowledge and verify project bindings before writing project notes. Ask before creating spaces. See [the agent workflow](skills/dayknow/SKILL.md).
