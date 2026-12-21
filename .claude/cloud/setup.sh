#!/usr/bin/env bash
# Cloud VM setup for the yagpdb-custom-commands repo (cloud suite adoption, TASK-49),
# run once by .claude/cloud/step0.md. Checks the toolchain `make ci` needs (git, make,
# go, node, python3), reports versions, and smoke-builds the emulator + yagmin CLIs.
# No venv and no installs: every check is stdlib (Go, Node, Python) against a checkout.
# CI pins go 1.27 / node 24; a mismatch warns, a tool missing fails.
# Exit 0 = toolchain ready; 1 = a required tool is missing, a version is below its floor,
# or the smoke build failed; 2 = refused (dev machine hostname, or a path under the owner's home).
set -u
local_host=${CLOUD_SETUP_LOCAL_HOST:-steamdeck}
owner_user=${CLOUD_SETUP_OWNER_USER:-deck}   # the dev machine's username; its home must never be a repo path here
deck_home="/home/$owner_user"
case "$(uname -n)" in "$local_host") echo "cloud setup: refusing on the dev machine ($(uname -n))" >&2; exit 2 ;; esac
# Covers the current directory only (step0 runs the script from the repo root), not the script's own location.
case "$(pwd -P)" in "$deck_home"|"$deck_home"/*) echo "cloud setup: refusing a path under the owner's home ($deck_home)" >&2; exit 2 ;; esac

echo "== host"
uname -n; nproc
. /etc/os-release 2>/dev/null && echo "${PRETTY_NAME:-unknown}"
for t in git make go node python3; do
  echo "$t: $(command -v "$t" || echo MISSING)"
done

fail=0
command -v git >/dev/null    || { echo "git: FAILED (required)"; fail=1; }
command -v make >/dev/null   || { echo "make: FAILED (required)"; fail=1; }
command -v go >/dev/null     || { echo "go: FAILED (required)"; fail=1; }
command -v node >/dev/null   || { echo "node: FAILED (deploy tooling tests need it)"; fail=1; }
command -v python3 >/dev/null || { echo "python3: FAILED (linter + deploy checks need it)"; fail=1; }
[ "$fail" = 1 ] && exit 1

echo "== versions (CI pins go 1.27 / node 24; a mismatch warns, below the floor fails)"
go_version=$(go version | awk '{print $3}')   # goX.Y.Z
node_version=$(node --version)                # vX.Y.Z
python3_version=$(python3 --version 2>&1 | awk '{print $2}')   # X.Y.Z
echo "$go_version, node $node_version, python $python3_version"
case "$go_version" in
  go1.2[6-9]*|go1.[3-9][0-9]*) : ;;
  *) echo "go version: FAILED (need go1.26+, per tools/emulator/go.mod, got $go_version)"; exit 1 ;;
esac
case "$go_version" in
  go1.27.*) : ;;
  *) echo "warning: go $go_version, CI pins go1.27 (vet/gofmt output may differ)" ;;
esac
node_major=${node_version#v}; node_major=${node_major%%.*}
case "$node_major" in ''|*[!0-9]*) echo "node version: FAILED (could not parse '$node_version')"; exit 1 ;; esac
[ "$node_major" -ge 18 ] || { echo "node version: FAILED (need >=18, got $node_version)"; exit 1; }
[ "$node_major" = 24 ] || echo "warning: node $node_version, CI pins 24"
# 3.9 = str.removeprefix (scripts/deploy-manifest.py); all ci python is stdlib
case "$python3_version" in
  3.*) : ;;
  *) echo "python3 version: FAILED (need python 3.x, 3.9 or later, got $python3_version)"; exit 1 ;;
esac
py_minor=${python3_version#3.}; py_minor=${py_minor%%.*}
case "$py_minor" in
  ''|*[!0-9]*) echo "python3 version: FAILED (could not parse '$python3_version')"; exit 1 ;;
esac
[ "$py_minor" -ge 9 ] || { echo "python3 version: FAILED (need >=3.9, got $python3_version)"; exit 1; }

echo "== smoke build"
make build-emulator build-yagmin >/dev/null || { echo "smoke build: FAILED"; exit 1; }
./bin/yagtest -version >/dev/null 2>&1 || { echo "yagtest: FAILED to run"; exit 1; }
echo "setup: ok"
