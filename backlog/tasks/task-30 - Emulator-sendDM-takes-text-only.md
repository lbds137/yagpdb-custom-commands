---
id: TASK-30
title: 'Emulator: sendDM takes text only'
status: Done
assignee: []
created_date: '2026-11-19T21:57:00Z'
updated_date: '2026-12-23T03:29:00Z'
labels:
  - emulator
dependencies: []
ordinal: 30000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** sendDM turns any argument into text; YAGPDB's takes an embed, a list of embeds or a complexMessage (parseMessageInput, context_funcs.go:74-86) and sends nothing for a message with no content, embed, file or components. No command calls sendDM (git grep 2026-09-25; grep 11-19 still none). Trigger: a command sendDMs an embed or a complexMessage.
<!-- SECTION:DESCRIPTION:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Shipped in PR #78 (1cabb49), merged 2026-12-22. sendDM takes any message input (embeds, components, files, complexMessage), adds YAGPDB's server-info row, replaces invite links and skips a refused DM silently. sent_messages: and files: take dm: true. The review asked whether the empty check should cover every argument: no, YAGPDB checks the first one only (context_funcs.go tmplSendDM).
<!-- SECTION:FINAL_SUMMARY:END -->
