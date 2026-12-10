#!/usr/bin/env bash
# Lab helper (read-only): prints the version of each tool and flags the ones that are missing.
# Updated 2026-12-06 for the Production install (course/platform/bootstrap/bootstrap.sh).
# Pins: course/platform/platform-lock.json. This script installs nothing.
set -u
need() { # name, version command...
  local name=$1; shift
  if command -v "$name" >/dev/null 2>&1; then
    printf '%-11s ok   %s\n' "$name" "$("$@" 2>&1 | head -n1)"
  else
    printf '%-11s MISSING\n' "$name"; missing=1
  fi
}
optional() {
  local name=$1; shift
  if command -v "$name" >/dev/null 2>&1; then
    printf '%-11s ok   %s\n' "$name" "$("$@" 2>&1 | head -n1)"
  else
    printf '%-11s absent (optional)\n' "$name"
  fi
}
missing=0
echo "--- needed by the Production install ---"
need docker  docker --version
need kind    kind version
need kubectl kubectl version --client
need git     git --version
need jq      jq --version
need curl    curl --version
echo "--- needed for the labs ---"
need go      go version                   # agents are written in Go with ADK; also installs kind and task
if command -v go >/dev/null 2>&1; then   # 1.27.5: the Go security release of 2026-12-08; every course go.mod declares it
  gov="$(GOTOOLCHAIN=local go env GOVERSION 2>/dev/null | sed 's/^go//')"
  if [ "$(printf '%s\n' 1.27.5 "$gov" | sort -V | head -n1)" != 1.27.5 ]; then
    echo "go          TOO OLD: $gov; install Go 1.27.5 or newer"; missing=1
  fi
fi
need kubectl-ate sh -c 'command -v kubectl-ate'   # the Substrate CLI: course/platform/bootstrap/install-kubectl-ate.sh
need kagent  sh -c "kagent version --client 2>/dev/null || kagent version"   # client for L1.4/L1.5: course/platform/bootstrap/install-kagent-cli.sh
if command -v kagent >/dev/null 2>&1 && ! kagent version --client 2>/dev/null | grep -q '"kagent_version":"1.0.1"'; then
  echo "kagent      WRONG VERSION: the Platform needs the 1.0.1 CLI (an older one cannot talk to it): course/platform/bootstrap/install-kagent-cli.sh"; missing=1
fi
echo "--- optional ---"
optional task   task --version            # short names for the commands: Taskfile.yml at the repo root and in course/platform
optional helm   helm version --short      # only for the Simple install and for reading charts; ArgoCD renders the charts
echo "target: kind v0.33.0 | kubectl v1.37.x | go >= 1.27.5 | kubectl-ate v1.0.1 | kagent v1.0.1 | task v3.54.0"
docker info >/dev/null 2>&1 || { echo "docker   daemon is NOT running"; missing=1; }
port="$(jq -r .access.hostPort "$(dirname "$0")/../../../platform/platform-lock.json" 2>/dev/null || echo 8080)"
if (exec 3<>"/dev/tcp/127.0.0.1/$port") 2>/dev/null; then
  echo "port     $port on 127.0.0.1 is in use (fine if your Platform cluster is already running)"
else
  echo "port     $port on 127.0.0.1 is free"
fi
exit $missing
