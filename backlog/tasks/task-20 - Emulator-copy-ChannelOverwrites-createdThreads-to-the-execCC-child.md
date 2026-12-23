---
id: TASK-20
title: 'Emulator: copy ChannelOverwrites + createdThreads to the execCC child'
status: In Progress
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-23T00:56:00Z'
labels:
  - emulator
dependencies: []
priority: medium
ordinal: 20000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** The execCC child context copies Channels, Threads and ThreadOrder (shipped 2026-10-20, TestExecCCChildThreads), but NOT ChannelOverwrites (not pinned by any test) and not createdThreads — a child creating a forum post after the caller created threads reuses IDs and overwrites the caller's Threads entry. Trigger: the next unit where a child creates a thread or forum post. Found by code reading 2026-10-04.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: Lila picked the emulator gaps (AskUserQuestion). Batch 1, design in .claude/dispatch/emulator-gaps-batch-1.md. Wider than filed: the child also misses ChannelsCannotSend (its send to a bot_cannot_send channel succeeds) and TemplateRoot; and the shared Threads map leaks a child's thread into the caller, where YAGPDB copies the guild set (context_funcs.go:1317-1325).
<!-- SECTION:NOTES:END -->
