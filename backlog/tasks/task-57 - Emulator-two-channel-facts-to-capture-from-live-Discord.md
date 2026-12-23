---
id: TASK-57
title: 'Emulator: two channel facts to capture from live Discord'
status: Deferred
assignee: []
created_date: '2026-12-23T03:32:00Z'
labels:
  - emulator
dependencies: []
ordinal: 55000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** Left open by PR #78 (TASK-31). (1) A createForumPost thread has AutoArchiveDuration 0 in the emulator: YAGPDB sends none, and which duration Discord picks isn't known. (2) The name and topic length limits of editChannelName and editChannelTopic (100; 1024, or 4096 in a forum or media channel) are from Discord's documentation, never checked against a live refusal. No command uses either. Trigger: a command reads a forum post's archive duration or edits a channel's name or topic, or the next live capture (TASK-26).
<!-- SECTION:DESCRIPTION:END -->
