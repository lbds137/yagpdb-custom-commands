---
id: TASK-29
title: 'Emulator: cembed returns a map, not a discordgo MessageEmbed'
status: Done
assignee: []
created_date: '2026-11-19T21:56:00Z'
updated_date: '2026-12-23T04:47:00Z'
labels:
  - emulator
dependencies: []
priority: medium
ordinal: 29000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred.** cembed returns the emulator's map (JSON keys: "title", "author") where YAGPDB's returns a *discordgo.MessageEmbed, so (cembed "title" "x").Title reads nothing here. A message read back holds discordgo-shaped embeds already. No command reads a cembed's fields directly (git grep; a cembed kept in a variable and read later was not traced). Trigger: a command reads one.
<!-- SECTION:DESCRIPTION:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Shipped in PR #80 (80075f8), merged 2026-12-22. cembed returns *discordgo.MessageEmbed, from YAGPDB's own CreateEmbed; the emulator's map type and its conversions are gone, and sent embeds go through discordgo's own validation.
<!-- SECTION:FINAL_SUMMARY:END -->
