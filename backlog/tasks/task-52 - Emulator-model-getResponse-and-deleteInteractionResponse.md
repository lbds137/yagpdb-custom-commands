---
id: TASK-52
title: 'Emulator: model getResponse and deleteInteractionResponse'
status: Done
assignee: []
created_date: '2026-12-18T17:40:00Z'
updated_date: '2026-12-22T06:53:00Z'
labels:
  - tools
dependencies: []
priority: low
ordinal: 50000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-50 shipped editResponse/editResponseNoEscape (kind edit / followup_edit, PR for TASK-50). Still unmodelled, per the function-map comment in tools/emulator/internal/runtime/engine.go and docs/design/emulator-interactions.md: getResponse (context_interactions.go:131-150), deleteInteractionResponse (:152-169), and editResponse calls that target another interaction's messages (warned, not modelled). Also InteractionResponseCheck has no content_equals (it exists on edited_messages checks only), so exact text of an interaction response must assert through edited_messages. Evidence: engine.go BuildFuncMap comment naming the two unmodelled functions.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21: deleteInteractionResponse shipped in PR #68 (TASK-55). Still open: getResponse, cross-interaction editResponse targets, content_equals on interaction responses. Take the PR #68 emulator low with it (a nonzero message ID that is really the original response's).
2026-12-22: done in PR #70 (getResponse, content_equals on interaction responses, the original's own ID naming the original). Deferred: calls that target another interaction's messages still warn and do nothing; trigger: a command passes a non-nil interaction token (none does today).
<!-- SECTION:NOTES:END -->
