---
id: TASK-55
title: >-
  /staff: the private On it note stays up beside a public answer; delete it once
  the answer posts
status: Done
assignee: []
created_date: '2026-12-22T01:26:00Z'
updated_date: '2026-12-22T04:00:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Grounding (2026-12-21, code read, nothing built; confirm lines before the spec):
- Ack: staff_slash.gohtml:126. Text replies already replace it (editResponse nil 0 in bump_reset, channel_activity:31, inactivity:55/116, staff_roles:41, batch_delrep:36, bootstrap:28, inactivity_prune_pick:139).
- Answers that leave it standing: embed_exec:109-116 with `Respond` (from inactivity:136/155/175/194/205, staff_roles:92/106/142, batch_delrep:63/72); bootstrap:117; inactivity_prune_pick's confirm message (:191, and check which of :142/:199 run on the /staff path); channel_activity_pager:244 (also a button handler: only its execCC path has an ack). Also check `/staff rules`: its handler was not read.
- `Respond` is also passed by /define and /pointer, which send no ack: there the original response IS the answer. So embed_exec needs a separate flag, set only by the /staff handlers.
- vendor tmplDeleteInteractionResponse(token, msgID, delay): default delay 10 s, so pass 0; it returns no error from Discord. Delete only after the followup's sendResponse has succeeded.
- Emulator: add it beside editResponse (runtime/interactions.go, engine.go function map, yagpdb_funcs.go, parse_test.go list).
- Rides along: the PR #66 lows in docs/local/next-pr-lows.md.

Spec: .claude/dispatch/task55-spec.md (2026-12-21). Sweep settled: /staff rules only edits the ack, so it needs no change. The delete goes in the run that sends the followup, never the execCC parent (race). embed_exec flag: DeleteAck.

Shipped 2026-12-21: PR #68 (1e99232), deployed to main (9 commands) and rose (3); the deployed tag moved. The live check waits on Lila: live-checks page step u5-ack-1 (does the private note vanish, and how does the line above the panel look). Review lows are in docs/local/next-pr-lows.md.
<!-- SECTION:NOTES:END -->
