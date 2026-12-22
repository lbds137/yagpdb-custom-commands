---
id: TASK-11
title: 'Bootstrap slash path: router needs Commands.bootstrap on a fresh server'
status: In Progress
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-22T18:03:00Z'
labels:
  - commands
dependencies:
  - TASK-2
priority: medium
ordinal: 11000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred; resolve BEFORE the twin batch flips bootstrap to trigger None (TASK-2).** /staff bootstrap goes through the router, which needs Commands.bootstrap — only config_sync fills that dict (hourly, for panel.json servers). On a brand-new server the slash path cannot bootstrap; only the text `bootstrap` can. Fix shape: keep bootstrap's text trigger, or give the router a fallback. Found 2026-10-04 (unit 5a review).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Promoted by Lila 2026-12-22 (AskUserQuestion): start now, ahead of the live checks.
<!-- SECTION:NOTES:END -->
