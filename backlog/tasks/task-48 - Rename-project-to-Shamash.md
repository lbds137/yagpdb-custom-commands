---
id: TASK-48
title: Rename project to Shamash
status: In Progress
assignee: []
created_date: '2026-11-29T20:03:00Z'
updated_date: '2026-12-22T00:29:00Z'
labels: []
dependencies: []
priority: low
ordinal: 46000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lila 11-29 (Deck session 96a99c2b, via AskUserQuestion): 'YAGPDB is a terrible name as it's a mouthful'; she picked Shamash (שמש, the synagogue caretaker / helper candle). Renames HER project only; the YAGPDB bot (botlabs-gg/yagpdb) keeps its name and the README still credits it as the platform. Scope: GitHub repo lbds137/yagpdb-custom-commands, local folder (seyag:rename-recovery skill for sessions/worktrees), package name, README title, fleet role (roles/yagpdb*.md, fleet ROLE label, outbox page id yagpdb-live-checks), memory mentions. Low priority, not urgent.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Repo-side part (2026-12-21, branch task-48-shamash): README/CLAUDE.md/Makefile/API_REFERENCE/ARCHITECTURE titles, package.json name, backlog project_name, Go module path github.com/lbds137/shamash/tools/emulator. Left for the GitHub/folder rename: REPO in scripts/deploy-manifest.py (raw URLs), the header comment of .claude/cloud/setup.sh, the vendor path in .claude/skills/yagpdb-delegation/SKILL.md, the live-checks page eyebrow and outbox id, fleet role, memory mentions.
<!-- SECTION:NOTES:END -->
