---
id: TASK-40
title: 'Free tier: /db and /cipher over the 10k cap'
status: Deferred
assignee: []
created_date: '2026-11-22T17:51:00Z'
updated_date: '2026-12-18T17:14:00Z'
labels:
  - free-tier
dependencies: []
priority: low
ordinal: 38000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
On a free-tier server the deploy refuses commands whose minified dist/free copy is over 10,000 panel characters. Measured 2026-11-22: dist/free/db/db_slash.gohtml 10,405 (it went over with the PR #32 /db set guardrails, TASK-16; it was 9,996) and dist/free/cipher/cipher_slash.gohtml 11,828. Same class as TASK-8 (/hebrew). All three servers are premium today, so nothing live is affected. Promote when a free-tier server is added: split, move data to a DB dict, or trim.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Lila 2026-11-22 (AskUserQuestion): swap db_slash out of the yagmin minify test and the deploy-manifest test for under-cap commands (prompt_post, edit_slash) and track /db's free-tier overage here.

2026-11-22 (TASK-44): premium headroom fixed by tabs; tabs don't change the minified copy (still 10,405). Split plan when this promotes: move export (dump) into an execCC child that answers the interaction itself (the child shares the root's Interaction pointer, slash-fleet.md Mechanics; the root then prints nothing). Export is about 1k characters of the source; re-measure the free copy after the move before choosing a second cut.

Deferred 2026-12-18 (drain, per Lila via Deck): promote when a free-tier server is added — trigger already in the description; all three deployed servers stay premium per deploy/panel.json (checked 2026-12-18).
<!-- SECTION:NOTES:END -->
