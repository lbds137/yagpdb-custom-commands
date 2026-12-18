---
id: TASK-47
title: Rename /staff announce/prune/prune_date back under an inactivity name
status: In Progress
assignee: []
created_date: '2026-11-24T12:54:00Z'
updated_date: '2026-12-18T17:22:00Z'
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

Deferred 2026-12-18 (drain, per Lila via Deck): final names await her confirmation — candidates per her 2026-11-24 "inactivity_" prefix pick: /staff inactivity_announce, /staff inactivity_prune, /staff inactivity_date (candidates sent to Deck 2026-12-18). Implementation is a $handlers + panel-row rename, quick once confirmed.

Un-deferred 2026-12-18, same day: Lila confirmed the three names ("Approve as listed", AUQ via Deck). Status Deferred → In Progress. Implementation: rename the router $handlers keys and the header's subcommand rows in staff_slash.gohtml (announce → inactivity_announce, prune → inactivity_prune, prune_date → inactivity_date) and update the affected tests; lands after TASK-50's PR (same file, that worker edits it first). Deploying the changed panel rows is Lila's.
<!-- SECTION:NOTES:END -->
