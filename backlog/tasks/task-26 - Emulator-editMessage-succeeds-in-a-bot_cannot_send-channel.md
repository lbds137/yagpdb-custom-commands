---
id: TASK-26
title: 'Emulator: editMessage succeeds in a bot_cannot_send channel'
status: Deferred
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-23T00:51:00Z'
labels:
  - emulator
dependencies: []
ordinal: 26000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** A bot_cannot_send channel refuses sends only: editMessage there still succeeds, though YAGPDB's ChannelMessageEditComplex would error too (context_funcs.go tmplEditMessage). Deferred 2026-09-27. Trigger: a command edits a message in a channel it did not just post to (channel_link only edits messages it just posted).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-22: premise probably wrong; stays Deferred. Discord's Edit Message docs (docs.discord.com/developers/resources/message) let the author edit content, embeds, flags and components and name no Send Messages requirement; YAGPDB only passes the REST call through (context_funcs.go:469). New trigger: a live probe that shows an edit refused in a channel the bot can't send to.
<!-- SECTION:NOTES:END -->
