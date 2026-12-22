# Cloud test yag-tmpl-77c1ae6e21-20261222T154310Z

Base 77c1ae6e21f74e207f6beb4aa694241e36086ff3. Usage gate: go (week=81% stop 98%, test-only).
Setup: rc=0. No MISSING or FAILED lines. Warning: node v22.24.0, CI pins 24.
make ci: rc=0, final line "✅ All checks passed".
Stages:
- Go tests (tools/emulator/...): all packages ok, no failures.
- Deploy tooling: 43/43 subtests pass; cloud_setup_test 14/14; panel.json check OK (60 mapped, 61 files, 1 unmanaged); deploy-manifest, changed-since-deploy, gen-config-sync tests OK.
- YAML template suite: Total 980 | Passed 980 | Failed 0 | Errors 0 | With warnings 53.
- Smoke (test-templates): Total 61 | Passed 46 | Asked for arguments 9 | Failed 0 | Skipped 6.
- Linter: Summary 133 warnings, 1 info; no errors.
- minify-check: dist/free up to date. test-minified: matches the normal run.
- gofmt: no output.
- shellcheck: SKIPPED: not installed (run: mise x shellcheck -- make lint-shell).
Nothing changed in repo code. Only files added: cloud-results/yag-tmpl-77c1ae6e21-20261222T154310Z/.
Unfinished: none.
