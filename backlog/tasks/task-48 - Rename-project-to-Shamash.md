---
id: TASK-48
title: Rename project to Shamash
status: Done
assignee: []
created_date: '2026-11-29T20:03:00Z'
updated_date: '2026-12-24T02:25:00Z'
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

2026-12-22 (agreed with Deck): order is GitHub rename, our PR (REPO in deploy-manifest.py etc.), then the folder move. Deck starts only after the fleet performance work and messages the YAGPDB session first; do not open the rename PR before that. The outbox page id yagpdb-live-checks STAYS (supersedes the scope line above).

2026-12-23 (Lila asked for the rename now): GitHub repo renamed to lbds137/shamash; both rulesets still active, old name redirects. PR #86 merged (REPO, cloud setup comment, vendor path, live-checks project name). Left: the folder move plus role file and label (Deck, after its own PR), then the old name in other repos (Night House comments and its test's public-repo list, one blog link; all redirect).

2026-12-23 21:24: Deck moved the folder, role file and label to shamash. Checked from the new folder: git status and fetch, backlog-lint, push-gate --check, and make deploy-manifest SERVER=main (raw URLs use the new name). Deck took the Night House and blog mentions. Closed with the PR that fixes the live-checks tab title.
<!-- SECTION:NOTES:END -->
