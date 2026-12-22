---
id: TASK-14
title: 'Multi-word /hebrew pyramid: rate-limited delayed runs drop promised embeds'
status: Done
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-22T19:30:00Z'
labels:
  - commands
dependencies: []
priority: medium
ordinal: 14000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** A multi-word /hebrew pyramid answers "N words follows" then schedules N delayed runs, but YAGPDB rate-limits delayed runs per channel (customcommands/bot.go:48, burst 10, 0.1/s) and DROPS a refused run without retry (handle_timed.go:66-69): a second 10-word pyramid in one channel within ~100s promises embeds that never come. The text pyramid shares the limit but promised nothing. Trigger: Lila sees it live, or the next pyramid change (say "up to" in the reply, or build all pyramids in one gematria call). Found 2026-10-04.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Promoted by Lila 2026-12-22 (AskUserQuestion): start now, ahead of the live checks.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Shipped in PR #75, deployed to main and rose 2026-12-22. Every word's pyramid runs at once through execCC, not as a delayed run, so the delayed-run limit no longer drops any. Live check pyr-1 is Lila's.
<!-- SECTION:FINAL_SUMMARY:END -->
