---
id: TASK-7
title: 'Slash-fleet rollout: remaining units + per-server steps'
status: Deferred
assignee: []
created_date: '2026-11-19T21:55:00Z'
updated_date: '2026-12-18T17:14:00Z'
labels:
  - slash-fleet
dependencies: []
priority: medium
ordinal: 20
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
**Deferred 2026-12-18 (drain). Triggers: Lila's next panel round retires contrast/rand_color on lotv; a free-tier server being added (which promotes TASK-40, the over-cap fixes any free deploy needs).** Ran from 2026-10-04 (unit 1 /color live on main, contrasts retired there). Design: docs/design/slash-fleet.md. Scope as filed: group related commands into roots (one level of subcommands, handle_slashcommand.go:125-140; a root holds the logic or execCC-dispatches), free-tier top-10 picks (10 free / 50 premium slash CCs), per-server steps: give lotv /color (color_slash 8.7k runes, under the free cap; deploy embed_exec's Respond/Embeds version first), then contrast/rand_color retire there fully (lotv 18, 16 stay only for lotv). No deployed server is free today (main, The Rose, lotv all premium per the panel, checked 2026-10-04).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Role parked: set back to To Do by Deck 2026-12-03 (Lila AUQ 12-03, Fable fleet review: parked roles' In Progress items go back to To Do). Resume when the role is unparked.

Deferred 2026-12-18 (drain, per Lila via Deck). In-repo parts shipped: every unit root from "Unit order" is built and holds a main panel row — deploy/panel.json checked 2026-12-18 (color_slash main 103 / rose 27 / lotv 25, hebrew_slash 104, gematria_slash 105, rule_slash 106, timestamp_slash 107, define_slash 108, hiatus_slash 109, unhiatus_slash 110, staff_slash 111, pointer_slash 112, setup_slash 113, cipher_slash 114); all except cipher_slash (main-only by design, per CLAUDE.md) also hold rose and lotv rows. The free-tier picks question was superseded by the minify-manifest approach (dist/free + make ci gates): a free server gets the whole under-cap suite, and its over-cap fixes are TASK-40's (deferred there; promotes when a free server is added) — so no separate free-server picks step remains. Remaining, owner-side: panel-delete contrast#18 + rand_color#16 on lotv (the description's "retire there fully" step; both also still hold rose rows — contrast#17, rand_color#15 — and whether rose's copies retire too is Lila's call at that step).
<!-- SECTION:NOTES:END -->
