#!/usr/bin/env bash
# Start one ephemeral runner for a PRIVATE repository; it takes one job and is gone. Nothing long-lived is stored:
# GitHub issues a single-use (just-in-time) configuration, which lives in a Secret for the life of the Pod.
#   RUNNER_IMAGE=localhost:30500/evals-runner@sha256:... ./run-once.sh OWNER/REPO
set -euo pipefail
REPO="${1:?OWNER/REPO}"; : "${RUNNER_IMAGE:?image by digest}"; K="kubectl --context ${KUBE_CONTEXT:-kind-platform}"; NS=ci-runner
[ "$(gh repo view "$REPO" --json visibility -q .visibility)" = PRIVATE ] \
  || { echo "refusing: $REPO is not private, anyone's pull request could run code in this cluster" >&2; exit 1; }
NAME="kind-$(date +%s)"
gh api -X POST "repos/$REPO/actions/runners/generate-jitconfig" -f name="$NAME" -F runner_group_id=1 -f 'labels[]=self-hosted' -f 'labels[]=kind-platform' \
  --jq .encoded_jit_config | tr -d '\n' | $K -n $NS create secret generic "$NAME" --from-file=jit=/dev/stdin
$K -n $NS apply -f - <<Y
apiVersion: v1
kind: Pod
metadata: {name: $NAME, labels: {app: evals-runner}}
spec:
  restartPolicy: Never
  automountServiceAccountToken: false
  activeDeadlineSeconds: 3600
  securityContext: {runAsNonRoot: true, runAsUser: 1001, runAsGroup: 1001, fsGroup: 1001, seccompProfile: {type: RuntimeDefault}}
  containers:
    - name: runner
      image: $RUNNER_IMAGE
      command: [sh, -c, 'J=\$ACTIONS_JIT; unset ACTIONS_JIT; exec ./run.sh --jitconfig "\$J"']
      env:
        - {name: ACTIONS_JIT, valueFrom: {secretKeyRef: {name: $NAME, key: jit}}}
        - {name: LANGFUSE_HOST, value: "http://langfuse-web.langfuse.svc.cluster.local:3000"}
        - {name: LANGFUSE_PUBLIC_KEY, valueFrom: {secretKeyRef: {name: langfuse-scores, key: public-key}}}
        - {name: LANGFUSE_SECRET_KEY, valueFrom: {secretKeyRef: {name: langfuse-scores, key: secret-key}}}
      securityContext: {allowPrivilegeEscalation: false, capabilities: {drop: [ALL]}}
      resources: {requests: {cpu: 200m, memory: 512Mi}, limits: {cpu: "2", memory: 2Gi}}
Y
$K -n $NS patch secret "$NAME" --type merge -p "{\"metadata\":{\"ownerReferences\":[{\"apiVersion\":\"v1\",\"kind\":\"Pod\",\"name\":\"$NAME\",\"uid\":\"$($K -n $NS get pod "$NAME" -o jsonpath='{.metadata.uid}')\"}]}}" >/dev/null
echo "runner $NAME started"
