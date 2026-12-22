---
id: TASK-53
title: >-
  find-missing-functions.sh is dormant: reads everyone/ and staff/ dirs removed
  in the reorg
status: Done
assignee: []
created_date: '2026-12-18T17:40:00Z'
updated_date: '2026-12-22T06:53:00Z'
labels:
  - tools
dependencies: []
priority: low
ordinal: 51000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
scripts/find-missing-functions.sh greps $PROJECT_ROOT/everyone and $PROJECT_ROOT/staff (lines 87 and 144) — both directories were removed by the commands/<topic>/ reorg, so the script exits 1 with no output. make analyze (Makefile:87-88) still calls it, so the analyze target silently does nothing. Fix: retarget the greps at commands/ (the current layout), or drop the script and its make target. Found during TASK-50's PR work (the script's IMPLEMENTED list was extended with editResponse/editResponseNoEscape there).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: done in PR #70. `make analyze` runs `yagtest check` over commands/, which exits 1 and names any function the emulator does not model. The script itself now has no caller; deleting it waits for the owner's yes.
<!-- SECTION:NOTES:END -->
