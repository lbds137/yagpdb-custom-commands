0. Run no usage gate here: the launcher's `## Usage gate` section (before Step 0) already gated this unit, judged with the launch's class. A gate run in Step 0 would judge the implementation class and could abort a unit the launcher admitted.
1. Run `bash .claude/cloud/setup.sh 2>&1 | tee /tmp/cloud-setup.out | tail -30`. It refuses to run on the owner's machine (exit 2): if it does, stop and report that.
2. Report every `MISSING` and `FAILED` line from the setup output in your report, plus the go/node version warnings if they appear. Do not work around a missing tool in the repo's code.
3. If setup exited non-zero, stop and report it: the gate cannot run on a broken or missing toolchain.
