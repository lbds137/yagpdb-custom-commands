---
id: TASK-54
title: >-
  Eight slash commands answer first from an execCC child: the late-response
  shape of TASK-50
status: Done
assignee: []
created_date: '2026-12-21T23:40:00Z'
updated_date: '2026-12-22T05:34:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Shipped 2026-12-22: PR #69 (908414e), deployed to main (12 commands) and rose (10); the deployed tag moved.

Pinned first with the emulator's `expired: true`: on the old commands every late answer or refusal leaked a 10062 template error publicly. Now an answer's catch drops only 10062 and re-sends on any other error; fixed-text refusals sit in a silent try. Changed: the eight slash roots, plus embed_exec, gematria, cipher_old and rules_pager, which answer for them.

Limits: emulator evidence only, since a late answer can't be forced on live YAGPDB. No Defer mode was added: a user whose answer is late still sees Discord's own failed interaction, and none has been seen on these eight. A slash root that answers directly has the same exposure in principle, but it answers at once.

The four review lows are in docs/local/next-pr-lows.md.
<!-- SECTION:NOTES:END -->
