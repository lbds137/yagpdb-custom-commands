---
id: TASK-23
title: 'Emulator: record modal field values in interaction_responses'
status: Done
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-22T01:41:00Z'
labels:
  - emulator
dependencies: []
priority: medium
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** A modal interaction response records its shape only — kind, title, custom_id, field ids — not each text input's value/placeholder/required/style. /edit's prefill (edit_tests.yaml) is pinned by modal shape alone; a prefill regression passes the suite. Promote before any unit needs to assert a modal field's value or placeholder: record the fields in the response and expose them to yaml assertions and snapshots (expect snapshot churn in modal tests).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Promoted 2026-12-21: TASK-6 asserts prefills. Own PR, before TASK-6's.

2026-12-21: shipped in PR #66. Response checks take field_values and placeholders; snapshots carry both. Two inputs sharing a custom ID collapse in the maps, and the emulator doesn't model Discord's refusal of them.
<!-- SECTION:NOTES:END -->
