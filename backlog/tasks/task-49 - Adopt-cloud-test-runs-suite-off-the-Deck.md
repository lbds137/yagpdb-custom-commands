---
id: TASK-49
title: Adopt cloud test runs (suite off the Deck)
status: Done
assignee: []
created_date: '2026-12-06T14:05:00Z'
updated_date: '2026-12-21T23:22:00Z'
labels: []
dependencies: []
priority: medium
ordinal: 47000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lila 12-06: "machine slowdown affects everyone"; move this repo's test suite to cloud test runs as a fairly high priority. Adoption path (deck-platform docs/cloud-first-tests-design-2026-12-02.md section 5): land .claude/cloud/{setup.sh,step0.md,suite.md} (copy the shape from a repo that has them, e.g. leket or etzah-mcp-server), get one green cloud-test run, then switch this repo's CLAUDE.md/role file so full suites and pre-push gates run through cloud-test (cloud-test record for push-gate). Local keeps single-file inner-loop checks only. Deck adds the repo to the usage meter (DP task). If the whole suite measures under ~1 min and light on CPU, record the numbers; Lila still decides whether it stays local.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
2026-12-18: adoption files are on PR #51 (branch worktree-agent-task49cloud). The first cloud run waits on the per-repo upload-consent prompt the CLI now shows on the VM — Lila answers it herself, one repo at a time (Deck 2026-12-18); no new run launches until Deck says she has accepted. Then: cloud-test record RUN for the push-gate stamp, and the CLAUDE.md/role-file flip to cloud-first as a follow-up change.

2026-12-21: done. Two cloud runs of the whole suite came back green on 2026-12-19 and were stamped for the push gate (harden-review-go-ca84d5535f, ledger-lane-5fd456f727). CLAUDE.md and the delegation skill now send the full suite through cloud-test; local runs are one test file or Go package.
<!-- SECTION:NOTES:END -->
