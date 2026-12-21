---
id: TASK-54
title: >-
  Eight slash commands answer first from an execCC child: the late-response
  shape of TASK-50
status: To Do
assignee: []
created_date: '2026-12-21T23:40:00Z'
labels:
  - commands
dependencies: []
priority: medium
ordinal: 52000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From PR #62's review (round 2, low 5); the sites read on 2026-12-21. With Defer mode None these send the interaction's first response only from an execCC child, inside a try whose catch calls sendResponse outside any try: pointer_slash, cipher_slash (decode child), color_slash, gematria_slash, timestamp_slash, hebrew_slash, define_slash, rule_slash. If the child answers after Discord's 3-second window, the user sees a failed interaction.

Not observed on any of them; /staff announce (TASK-50) is the only recorded failure, and it had more posts before its answer. Unknown: whether a child's 10062 also reaches the channel as a public template error, as it did there.

To do:
- Pin the behaviour with the emulator's `expired: true` (interaction_responses, sent messages) for one of the eight.
- If an error leaks publicly, wrap the catch's sendResponse in a silent try (and the child's answer, in embed_exec / gematria / rules_pager). Consider an ack or a Defer mode only if a late answer is actually seen: it changes what users see.
- Or record here why the shape is safe.
<!-- SECTION:DESCRIPTION:END -->
