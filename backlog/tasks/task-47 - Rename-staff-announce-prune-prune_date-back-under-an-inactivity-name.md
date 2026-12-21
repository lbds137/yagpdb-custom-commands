---
id: TASK-47
title: Rename /staff announce/prune/prune_date back under an inactivity name
status: Done
assignee:
  - yagpdb
created_date: '2026-11-24T12:54:00Z'
updated_date: '2026-12-21T23:51:00Z'
labels:
  - ux
dependencies: []
priority: medium
ordinal: 45000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lila 11-23: "this is not a generic announcement... before the command renames the namespace was /inactivity. staff makes sense as a category though". YAGPDB slash commands have ONE subcommand level (SlashCommandSubcommand has Options only, customcommands.go:166-174), so /staff inactivity announce cannot nest. Names confirmed by Lila 2026-12-18 (AUQ via Deck, "Approve as listed"). Panel rows change; the router maps the new names to the inactivity handler (staff_slash.gohtml $handlers).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Lila 2026-11-24 AUQ "inactivity_ prefix": /staff inactivity_announce (which: start/end/remind menu, TASK-46), /staff inactivity_prune [user], /staff inactivity_date date.
Priority medium (11-24): a user-visible fix Lila asked for, unblocked by TASK-46, but the current names still work, so nothing is broken meanwhile.

2026-12-18: briefly Deferred awaiting her word on the final names (the 11-24 AUQ picked the prefix; the full names are hers to confirm), then Lila approved them via Deck ("Approve as listed") the same day — status In Progress, claimed by this session (assignee `yagpdb`, set through the CLI). Implementation: rename the router $handlers keys and the header's subcommand rows in staff_slash.gohtml (announce → inactivity_announce, prune → inactivity_prune, prune_date → inactivity_date) and update the affected tests; starts after TASK-50's PR (same file — the pinned CLI can't set a dependencies field post-create, so the block lives in prose). Kept In Progress while blocked rather than Deferred on purpose: the claim keeps another worker off the same file while TASK-50's PR is in flight (choice recorded per PR #53's review round). Deploying the changed panel rows is Lila's.

2026-12-21: built. Router keys, header rows, the two "use /staff inactivity_date" hints, tests, live-checks page and docs renamed; option names and the handler's Action values unchanged. The same PR carries three lows of PR #62: the ack now reads "⏳ On it. If nothing replaces this, the answer is below." (Lila 12-21, AskUserQuestion), inactivity.gohtml's stale ack comments, and why the handlers' edits are in no try. Not live until the deploy round; the live check of /staff inactivity_announce also closes TASK-50's.
<!-- SECTION:NOTES:END -->
