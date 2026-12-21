---
id: TASK-51
title: Wire shellcheck into make lint
status: Done
assignee: []
created_date: '2026-12-18T17:25:00Z'
updated_date: '2026-12-21T23:26:00Z'
labels:
  - tools
  - ci
dependencies: []
priority: low
ordinal: 49000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
PR #51 review (2026-12-18): running shellcheck on .claude/cloud/setup.sh would have caught one of the six findings (the single-item for loop) — a plain-shell defect in the one .sh file. The other findings were either in the .md runner files' embedded commands, which shellcheck does not read, or outside what shellcheck checks (it does not verify a variable is numeric before `[ ... -ge ... ]`); those stay on review coverage. Proposal: add a shellcheck step to make lint (or a separate make target the CI job runs) covering .claude/cloud/*.sh and any future runner scripts. shellcheck is NOT installed on the Deck today — installing it is part of this task (distrobox tools manifest or host package, Deck rules: no ad-hoc dnf on the host). Also include a small exit-2 refusal-path test using the existing CLOUD_SETUP_LOCAL_HOST / CLOUD_SETUP_OWNER_USER overrides (PR #51 review round 2, finding 7).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-21: done. make lint runs shellcheck -S warning on every tracked .sh file (make lint-shell). A missing shellcheck fails on GitHub's runner and is a printed skip elsewhere; on the Deck: mise x shellcheck -- make lint-shell. Its first run found a pipefail race in scripts/test-all-templates.sh, fixed. scripts/cloud_setup_test.py (make test-deploy) pins setup.sh's version floors and the exit-2 hostname refusal.
<!-- SECTION:NOTES:END -->
