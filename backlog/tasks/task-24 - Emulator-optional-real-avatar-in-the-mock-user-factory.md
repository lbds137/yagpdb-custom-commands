---
id: TASK-24
title: 'Emulator: optional real avatar in the mock user factory'
status: Done
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-23T02:13:00Z'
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

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Shipped in PR #77 (0b9f325), merged 2026-12-22. A test's avatars: map (user ID to avatar hash) gives mock users a real avatar, so the cdn avatar URL can be asserted. Used by the avatar_menu tests; documented in the yagpdb-emulator skill.
<!-- SECTION:FINAL_SUMMARY:END -->
