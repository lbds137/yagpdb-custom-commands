Run this repo's push gate once on this VM and return the complete output through git. This is a test run, so change nothing in the repo's code: the only files you add are under `@RESULTS@/`.

1. Run the whole gate in one Bash call (timeout 600000 ms), all output to `/tmp/suite.out 2>&1`, the aggregate exit code to `/tmp/suite.rc`:

   ```bash
   make ci > /tmp/suite.out 2>&1
   echo rc=$? > /tmp/suite.rc
   ```

   `make ci` is the repo's whole gate (Go vet + unit tests, the YAML template suite, a smoke run of every command, the command linter, the deploy tooling checks, the minified-build checks, gofmt); it sets CI=true itself, and takes ~1-3 minutes on a warm VM.

   If the call times out, first run `pgrep -x make`: if a run is still alive, do not start another; poll `/tmp/suite.rc` every 2 minutes, at most 10 minutes; if it still has not appeared, stop and report the timeout with the pgrep output. Only when nothing is running and `/tmp/suite.rc` is absent, rerun the same call.
2. A stage's full output stays in `/tmp/suite.out`; the report needs each stage's result line, the final pass/fail line, and, for a failure, that stage's error tail — not the whole log.
3. `mkdir -p @RESULTS@ && git rev-parse HEAD > @RESULTS@/head.txt && cp /tmp/cloud-setup.out /tmp/cloud-setup.rc /tmp/suite.out /tmp/suite.rc @RESULTS@/`, then save `nproc; free -g; uname -a; go version; node --version; python3 --version` to `@RESULTS@/host.txt`. `head.txt` must be written before any commit: it is the tree the suite ran on.
4. `git add @RESULTS@ && git commit -m "cloud-test: suite output"`, then push the branch (see Delivery). The pushed files are the deliverable: the driver reads them from git, not from your report.
5. In the report, give rc, each stage's result line, the suite summary line, and every `MISSING` / `FAILED` line from setup, verbatim. Do not analyse the failures.
