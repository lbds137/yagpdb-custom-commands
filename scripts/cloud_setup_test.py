#!/usr/bin/env python3
"""Test .claude/cloud/setup.sh's refusals and version floors, run in `make ci`.

Runs the real script in one throwaway directory per case, with stub go/node/python3/make
first on PATH, so no version here is this machine's. A passing case removes its directory;
a failing one keeps it and prints its path.
"""
import os
import shutil
import subprocess
import sys
import tempfile

SETUP = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
                     ".claude", "cloud", "setup.sh")
OK = {"go": "go1.27.1", "node": "v24.1.0", "python3": "3.13.2"}

# (what changes from OK, exit code, text the output must hold)
VERSIONS = [
    ({}, 0, "setup: ok"),
    ({"go": "go1.25.9"}, 1, "go version: FAILED"),
    ({"go": "go1.26.0"}, 0, "warning: go go1.26.0"),
    ({"go": "go1.28rc1"}, 0, "warning: go go1.28rc1"),
    ({"go": "go1.30.0"}, 0, "warning: go go1.30.0"),
    ({"node": "v17.9.1"}, 1, "node version: FAILED"),
    ({"node": "v18.0.0"}, 0, "warning: node v18.0.0"),
    ({"node": "nightly"}, 1, "could not parse 'nightly'"),
    ({"python3": "3.8.20"}, 1, "python3 version: FAILED (need >=3.9"),
    ({"python3": "3.9.0"}, 0, "setup: ok"),
    ({"python3": "3.10.1"}, 0, "setup: ok"),
    ({"python3": "4.0.0"}, 1, "need python 3.x"),
    ({"python3": "3.x"}, 1, "could not parse '3.x'"),
]


def stub(path, body):
    with open(path, "w", encoding="utf-8") as f:
        f.write("#!/bin/sh\n" + body + "\n")
    os.chmod(path, 0o755)


def run(versions, local_host="no-such-host", env_extra=None):
    """Returns (the case's directory, exit code, output)."""
    root = tempfile.mkdtemp(prefix="yagpdb-cloud-setup-test-")
    tools = os.path.join(root, "tools")
    os.makedirs(tools)
    os.makedirs(os.path.join(root, "bin"))
    stub(os.path.join(tools, "go"), f"echo 'go version {versions['go']} linux/amd64'")
    stub(os.path.join(tools, "node"), f"echo '{versions['node']}'")
    stub(os.path.join(tools, "python3"), f"echo 'Python {versions['python3']}'")
    stub(os.path.join(tools, "make"), "exit 0")
    stub(os.path.join(root, "bin", "yagtest"), "exit 0")
    env = dict(os.environ, PATH=tools + os.pathsep + os.environ["PATH"],
               CLOUD_SETUP_LOCAL_HOST=local_host, CLOUD_SETUP_OWNER_USER="no-such-user")
    env.update(env_extra or {})
    done = subprocess.run(["bash", SETUP], cwd=root, env=env, capture_output=True, text=True)
    return root, done.returncode, done.stdout + done.stderr


def main() -> int:
    cases = [(f"versions {change or 'as pinned'}", run({**OK, **change}), code, text)
             for change, code, text in VERSIONS]
    cases.append(("the dev machine's hostname", run(OK, local_host=os.uname().nodename),
                  2, "refusing on the dev machine"))
    # the owner's home as the working directory: the script reads it through pwd -P, so an
    # exported pwd function stands in for the builtin and nothing is written under the home
    cases.append(("a path under the owner's home",
                  run(OK, env_extra={"BASH_FUNC_pwd%%": "() { echo /home/no-such-user/checkout; }"}),
                  2, "refusing a path under the owner's home"))
    failures = 0
    for name, (root, code, output), want_code, want_text in cases:
        if code != want_code or want_text not in output:
            failures += 1
            print(f"FAIL: {name}: want exit {want_code} with {want_text!r}, got {code}:\n{output}"
                  f"\nkept for inspection: {root}")
        else:
            shutil.rmtree(root)
    print(f"cloud_setup_test: {len(cases) - failures}/{len(cases)} passed")
    return 1 if failures else 0


if __name__ == "__main__":
    sys.exit(main())
