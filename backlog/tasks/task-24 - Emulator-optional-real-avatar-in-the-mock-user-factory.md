---
id: TASK-24
title: 'Emulator: optional real avatar in the mock user factory'
status: To Do
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-23T00:58:00Z'
labels:
  - emulator
dependencies: []
priority: low
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** The mock user factory hardcodes a no-avatar user, so avatar URL assertions only exercise the computed default-avatar path; a real cdn/avatars/<id>/<hash>.png URL is unreachable in tests (size passthrough pinned by avatar_menu_tests). Promote when a unit needs to assert a real avatar URL: give the factory an optional avatar field.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: Lila picked the emulator gaps (AskUserQuestion). Batch 1, design in .claude/dispatch/emulator-gaps-batch-1.md.
<!-- SECTION:NOTES:END -->
