---
id: TASK-58
title: 'Emulator: capture which message fields Discord fills'
status: Deferred
assignee: []
created_date: '2026-12-23T05:30:00Z'
labels:
  - emulator
dependencies: []
priority: medium
ordinal: 56000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** Left open by the TASK-34 Message unit. The emulator leaves MentionRoles, MentionEveryone, Mentions, Reactions, Flags, WebhookID, ReferencedMessage, Interaction and the other fields listed in docs/FUTURE_IMPROVEMENTS.md at zero, so ContentWithMentionsReplaced changes nothing. What Discord sends in each (on a trigger message, a reply, an interaction response and a fetched message) has not been captured. No command reads them. Trigger: a command reads one of these fields, or the next live capture (TASK-26).
<!-- SECTION:DESCRIPTION:END -->
