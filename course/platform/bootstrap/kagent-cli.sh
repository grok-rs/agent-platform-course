#!/usr/bin/env bash
# Runs the kagent CLI against the Platform's kagent controller. The controller's API has no address outside
# the cluster, so this opens a port-forward to svc/kagent-controller for the length of one command.
# Usage:  ./bootstrap/kagent-cli.sh agent list
#         CLUSTER=platform ./bootstrap/kagent-cli.sh agent session list
#         KAGENT_BIN=/path/to/kagent ./bootstrap/kagent-cli.sh version
# The local port is a free one picked by kubectl; KAGENT_PORT=<port> fixes it.
set -euo pipefail
CLUSTER="${CLUSTER:-platform}"
KAGENT="${KAGENT_BIN:-kagent}"
PORT="${KAGENT_PORT:-}"
ctx="kind-$CLUSTER"

command -v "$KAGENT" >/dev/null || { echo "error: no kagent CLI; run ./bootstrap/install-kagent-cli.sh (or: task install-kagent)" >&2; exit 1; }
if [[ "$*" == "version --client" ]]; then exec "$KAGENT" version --client; fi

log="$(mktemp)"
kubectl --context "$ctx" -n kagent port-forward svc/kagent-controller "$PORT:8083" >"$log" 2>&1 &
pf=$!
trap 'rc=$?; kill "$pf" 2>/dev/null; wait "$pf" 2>/dev/null || true; rm -f "$log"; exit $rc' EXIT
for _ in $(seq 1 60); do
  grep -q 'Forwarding from' "$log" && break
  kill -0 "$pf" 2>/dev/null || { echo "error: port-forward to kagent-controller in $ctx failed:" >&2; cat "$log" >&2; exit 1; }
  sleep 0.5
done
# "Forwarding from 127.0.0.1:54321 -> 8083"
port="$(sed -n 's/^Forwarding from 127\.0\.0\.1:\([0-9]*\) .*/\1/p' "$log" | head -n1)"
[[ -n "$port" ]] || { echo "error: no port-forward to kagent-controller in $ctx after 30s" >&2; cat "$log" >&2; exit 1; }
url="http://127.0.0.1:$port"
"$KAGENT" --api-url "$url" --gateway-url "$url" -n kagent "$@"
