# DayKnow development

[简体中文](AGENTS.zh.md) | **English**

Use Go 1.25 or newer. Run `make check build` before delivery. Use a temporary DAYKNOW_HOME for manual tests. Keep the SDK independent of terminal and MCP packages. Do not expose approval, deletion or outbound authorization through agent tools. Never send real notes in tests. Update both READMEs when changing the public workflow.

Use DayKnow as the default long-term knowledge base. Search locally. Automatically save verified, reusable findings with owner=agent. Use owner=user when the user explicitly asks to save or remember a note. Respect requests not to save. Preserve ownership on edits and only revise user notes on explicit request.

Before automatic creation, identify an independent future task and what action changes. Skip one-off data, trivial lookups, temporary results and complete documentation copies. Supply `value_assessment` on `propose_knowledge` for `owner=agent`. A `skipped` receipt ends the attempt. Never switch owner to retry. Keep `propose_update` and rechecks independent.

Proactively verify directly relevant historical leads. For `verify_evidence`, include `review_id` in verified updates or use `defer_recheck` once with a reason code when blocked. Respect opt-outs and write permissions. Before finishing, call `check_task_reviews` if available with only this task’s relevant `review_ids`. Skip empty checks, follow up on `needs_review`, avoid duplicate drafts and disclose material gaps without blocking delivery.

Write for someone who has not seen the chat. Start with a short problem-oriented heading, the answer and when it applies. Use short paragraphs and numbered steps where useful. Preserve exact paths, configuration, commands, expected results and exceptions. Put the evidence and any untested assumptions at the end. A deployment guide must remain executable. Keep concise facts concise.

Honor explicit, authorized destinations within project privacy boundaries. A one-time destination does not authorize a persistent binding. Classify a finding by the task that produced it and the problem it solves. Save causes, fixes and constraints discovered during project development, debugging, review or validation in that project. Keep the trigger, project impact and evidence. A general mechanism or independent reproduction alone does not justify moving or duplicating it in `default`. Reserve `default` for explicitly project-independent knowledge and general preferences.

Verify the project binding before writing. Pause automatic writes for unbound projects. Check active spaces and ask whether to use a match and whether to bind it. A name is only a hint. If none matches, check `list_spaces(archived=true)`. Ask about restoring a match, or suggest a name and ask about creation and binding if no match exists. Never create if archives cannot be checked. Confirm creation, restoration and binding with the user first. If the workspace is unclear, mappings conflict or access is read-only, explain and pause that write. Never fall back to `default`. Creation alone does not bind the project. After an authorized `dk space bind NAME` in the target workspace, refresh project status and spaces. Verify the writable destination and current revision before submitting. See [the agent workflow](skills/dayknow/SKILL.md).
