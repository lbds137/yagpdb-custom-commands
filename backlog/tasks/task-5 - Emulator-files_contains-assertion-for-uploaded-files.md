---
id: TASK-5
title: 'Emulator: files_contains assertion for uploaded files'
status: To Do
assignee: []
created_date: '2026-11-19T21:55:00Z'
updated_date: '2026-12-23T00:58:00Z'
labels:
  - emulator
  - tests
dependencies: []
priority: low
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** The emulator's YAML tests cannot assert an uploaded file's content (complexMessage "file"/"filename"): only a snapshot pins it. Add a files_contains (or files: list with filename/content_contains) check to sent_messages / interaction_responses, mirroring components_contains. Trigger: the next command that uploads a file, or a CSV format change a snapshot diff would hide in noise. (Found 2026-09-27 building the CSV download.)
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: Lila picked the emulator gaps (AskUserQuestion). Batch 1, design in .claude/dispatch/emulator-gaps-batch-1.md.
<!-- SECTION:NOTES:END -->
