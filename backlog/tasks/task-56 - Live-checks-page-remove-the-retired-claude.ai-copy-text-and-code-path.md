---
id: TASK-56
title: 'Live-checks page: remove the retired claude.ai copy (text and code path)'
status: Done
assignee: []
created_date: '2026-12-22T07:20:00Z'
updated_date: '2026-12-22T07:39:00Z'
labels: []
dependencies: []
references:
  - docs/live-checks.html
priority: low
type: chore
ordinal: 54000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/live-checks.html line 389 tells Lila that the Deck syncs ticks with a claude.ai copy at :17 and :57. That sync is retired: deck-outbox-sync's help says legacy url/claude fields are ignored, and get_artifact on the old link answers not found (2026-12-22). Ticks live on the Deck only. The claude.ai db branch in the script (from line 628) is dead with it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 The page says ticks save on the Deck, with no mention of a claude.ai copy
- [x] #2 The claude.ai db code path is removed and ticks and notes still save on the tailnet page
- [x] #3 The page is reinstalled with deck-outbox-page
<!-- AC:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
PR #72 (abda5c2): the page saves to the Deck only; the footer text and the claude.ai code are gone. Saving was checked in a headless browser against a stub endpoint, not by writing Lila's real ticks. Installed 2026-12-22; her 16 ticks read the same before and after.
<!-- SECTION:FINAL_SUMMARY:END -->
