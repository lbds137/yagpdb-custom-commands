---
id: TASK-51
title: Wire shellcheck into make lint
status: To Do
assignee: []
created_date: '2026-12-18T17:25:00Z'
labels:
  - tools
  - ci
dependencies: []
priority: low
ordinal: 49000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
PR #51 review (2026-12-18): running shellcheck on .claude/cloud/setup.sh would have caught two of the six findings (the exit-code-eating pipeline in step0.md's runner text and the single-item for loop). Neither is shell code the suite runs, but the runner scripts are code a VM executes verbatim. Proposal: add a shellcheck step to make lint (or a separate make target the CI job runs) covering .claude/cloud/*.sh and any future runner scripts. shellcheck is NOT installed on the Deck today — installing it is part of this task (distrobox tools manifest or host package, Deck rules: no ad-hoc dnf on the host).
<!-- SECTION:DESCRIPTION:END -->
