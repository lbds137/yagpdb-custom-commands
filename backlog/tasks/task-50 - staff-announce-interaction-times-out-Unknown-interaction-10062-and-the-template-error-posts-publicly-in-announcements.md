---
id: TASK-50
title: >-
  /staff announce: interaction times out (Unknown interaction 10062) and the
  template error posts publicly in #announcements
status: Done
assignee: []
created_date: '2026-12-07T03:32:00Z'
updated_date: '2026-12-22T01:26:00Z'
labels:
  - bug
  - staff
  - user-visible
dependencies: []
priority: high
type: bug
ordinal: 48000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Observed** (Lila's screenshot, 12-06 22:30, Gay Night House #announcements):
- Lila ran `/staff announce`. Discord showed her "The application did not respond" (ephemeral).
- The Inactivity Prune Reminder embed and the @Inactive role ping DID post.
- YAGPDB then posted publicly in #announcements: "An error caused the execution of the custom command template to stop: Failed executing CC #40, line 115, row 15: executing "CC #40" at <sendResponse nil (complexMessage "content" (print "Posted the " $heading ".") "ephemeral" true)>: error calling sendResponse: HTTP 404 Not Found, {"message": "Unknown interaction", "code": 10062}".

**Code** (read, not runtime-confirmed):
- `commands/members/inactivity.gohtml` ~L114-117 sends the ephemeral ack with `sendResponse` as the INITIAL interaction response, after the embed and ping.
- `commands/members/staff_slash.gohtml` execCCs inactivity and never defers (no deferResponse/editResponse in either file).

**Hypothesis** (not runtime-confirmed): the 3-second initial-response window expires before inactivity's ack (execCC hop + embed + ping), so the interaction token is dead (10062). The public template error is the failed ack leaking into the channel.

**Fix direction:**
- Ack/defer the interaction (ephemeral) in `staff_slash` before the execCC, then follow up from inactivity.
- Make sure a failed ack cannot leak the template error into the public channel.
- Sweep the other `staff_slash` subcommands that execCC (prune, prune_date, and others) and the other `*_slash` commands that execCC for the same pattern.
- Add an emulator case (`tools/emulator`) for the slow path.

Per seyag discord-design-language: the 3-second ack window.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21: fixed. staff_slash acks at once (ephemeral), the handlers' text replies are editResponse edits of that ack, and an ack that fails ends the run: no handler runs and no template error posts. Every response in the router is in a silent try. Sweep: the seven /staff handlers and inactivity_prune_pick. Emulator: editResponse, and interaction expired: true for the closed 3-second window (both regression tests red on the previous router). Live behaviour is not yet verified: it needs one /staff announce after the deploy.

2026-12-21, Lila live: /staff inactivity_prune works (the ack and the reusable public menu both appear). The inactivity_announce check is still open.
<!-- SECTION:NOTES:END -->
