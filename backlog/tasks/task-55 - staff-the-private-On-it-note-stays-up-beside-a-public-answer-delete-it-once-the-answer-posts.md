---
id: TASK-55
title: >-
  /staff: the private On it note stays up beside a public answer; delete it once
  the answer posts
status: To Do
assignee: []
created_date: '2026-12-22T01:26:00Z'
labels:
  - commands
  - user-visible
dependencies: []
priority: medium
ordinal: 53000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lila, 2026-12-21, after a live /staff inactivity_prune: likes the flow and that the menu sticks around for reuse, but it leaves two messages, and the note about being replaced never is.

Cause (code): staff_slash sends an ephemeral ack (needed: Discord's 3-second window, TASK-50). Text replies edit it (editResponse nil 0); embed and panel answers (embed_exec Respond, inactivity_prune_pick, bootstrap, the activity pager) are followups, so the ack stays.

Fix: KEEP the menu public and persistent. After a followup answer has posted, delete the ack with deleteInteractionResponse nil 0 0 (vendor context_interactions.go:148, context.go:1011: message id 0 with a token deletes the original response). Only on the /staff path: embed_exec also answers slash roots that sent no ack, where the original response IS the answer, so it needs its own flag. Sweep every /staff handler. Change the ack text to a plain On it. The emulator has no deleteInteractionResponse yet: add it, with tests that fail on today's commands. Confirm live with one /staff inactivity_prune.
<!-- SECTION:DESCRIPTION:END -->
