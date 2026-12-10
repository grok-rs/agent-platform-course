name: kagent-platform
description: Install, configure or debug kagent in the Platform under course/platform (the kagent-crds and kagent ArgoCD Applications). Use when changing kagent chart values, the default ModelConfig, harnesses, the Substrate worker pool, telemetry, the kagent UI behind oauth2-proxy, or when an Agent does not reach Ready or a Session does not start.

# kagent in the Platform

Chart values that are not set in this repo are not described here: read them with `helm show values oci://<repo>/<chart> --version <version>` (repo, chart and version from `platform-lock.json`) before you rely on one. `AGENTS.md` wins on pins: never change a version without a dated proposal and Dmytro's approval.

Status: the two Applications were `observed` Synced and Healthy on 2026-12-04 and 2026-12-06 (kagent `v1.0.1`).

## How it is installed here

Files: `course/platform/apps/templates/wave0-foundations.yaml` (CRDs), `wave6-kagent-gateway.yaml` (kagent), `apps/values.yaml` (`model`), `components/postgres/` (database), `components/sso/` (oauth2-proxy Secret), `components/ingress/values.yaml` (route).

| Item | Value |
|---|---|
| Applications | `kagent-crds` wave 0 (prune off, `Delete=false`: removing a CRD removes every Agent, Harness and ModelConfig), `kagent` wave 6 (prune on), namespace `kagent` |
| Agents from Git | Application `agents` wave 8 (prune on): plain manifests in `components/agents/`, namespace `kagent` |
| Charts | `charts.kagentCrds` and `charts.kagent` in `platform-lock.json` (OCI, `ghcr.io/kagent-dev/kagent/helm`), release `kagent` |
| Needs first | namespace `kagent` with label `ate.dev/api-access: "true"` (wave -1); CNPG Cluster `kagent-pg` and Secrets `kagent-postgres-owner`, `kagent-postgres-readwrite` (wave 2, `cnpg-postgres`); Substrate (waves 1 to 5, `substrate-platform`); Secret `kagent-oauth2-proxy` (wave 1, `keycloak-sso`) |
| Database | external, `database.postgres.clientCertificate.enabled: false`; the chart reads the two connection Secrets (password and `sslmode=require`) |
| Substrate link | `config.substrate.apiEndpoint: dns:///api.ate-system.svc:443`, `routerUrl: https://atenet-router.ate-system.svc:443`, `controller.substrateClientCertificate.enabled: true` |
| Worker pool | `substrateWorkerPool.create: true`, image `images.workerGvisor` from the lock file. The pool is the WorkerPool `kagent-default` |
| Harnesses | `harnesses.enabled: true`; the install test expects `claude-default`, `codex-default`, `kagent-default` |
| Model | `providers.default: openAI`, `baseUrl: http://agentgateway-proxy.agentgateway-system.svc.cluster.local/v1`, **no** `apiKeySecretRef`: the gateway holds the key. Model name and `apiFormat` come from `apps/values.yaml` (`model.name`, else the provider's default; `model.apiFormat`). The object is the ModelConfig `default-model-config` |
| Telemetry | controller and every agent runtime send traces by gRPC to `otel-opentelemetry-collector.observability.svc.cluster.local:4317`; `runtimeDefaults.telemetry.captureContent: true` |
| UI | chart sub-chart `oauth2-proxy` (enabled) in front of `kagent-ui:8080`; the route `kagent.localhost` ends at `kagent-oauth2-proxy:4180`, never at the UI |
| Controller API | `kagent-controller.kagent.svc:8083`, `config.server.auth.mode` left at `insecure` |

## Rules that bite

1. **kagent always speaks the OpenAI chat API to the gateway.** A provider change is made in `apps/values.yaml` (`model.provider`, set by `bootstrap.sh` from the key it finds) and in the gateway backend, never by giving kagent a provider key. The gateway translates for Anthropic and Gemini.
2. **Never put a key in the ModelConfig or in Git.** The only copy is the Secret `agentgateway-system/llm-secret`, written by `bootstrap.sh` from the shell or an env file.
3. **The UI is protected, the controller is not**. `trusted-proxy` is the Day 3 hardening step and was not run; the `v1.0.1` CLI cannot send a token.
4. **oauth2-proxy never uses the public URL from inside the cluster.** `x.localhost` resolves to `::1` in a pod, so discovery is off: `login-url` is the public issuer, `redeem-url` and `oidc-jwks-url` are Keycloak's Service. Keep the three in step with `access.hostPort` and `access.realm`.
5. **`cookie-secure: false` is for http on localhost only.** With TLS in front, set it back to true.
6. **`captureContent: true` puts prompts and answers on spans.** It is the learner's own data on localhost; for sensitive data set it to false and say so in the lab.
7. **The first Agent is slow.** Ready means the golden snapshot exists; the install test allows a separate timeout for it (`AGENT_READY_TIMEOUT_S`).
8. **The CLI must match the chart.** The install test skips the Session and chat checkpoints when `kagent version --client` is not `charts.kagent.version`; pass the pinned binary with `KAGENT_CLI`. Install it with `course/platform/bootstrap/install-kagent-cli.sh` (version and SHA-256 from `kagentCli` in the lock file). From a terminal, `bootstrap/kagent-cli.sh <args>` (or `task kagent -- <args>`, `task agents`, `task chat`) opens a port-forward to `svc/kagent-controller` on a free local port for one command; `KAGENT_BIN` picks the binary.

## Known failures

- **Agent Ready, every turn fails with 401 or 403:** the gateway has no key (`llm-secret` missing or empty), or the key is for another provider than `model.provider`. Run `bootstrap.sh` again with the key; do not edit the ModelConfig.
- **`kagent-controller` does not start:** check, in order, `kagent-pg` is "Cluster in healthy state", the two connection Secrets exist, and Substrate's `ate-api-server` is available. A default-deny NetworkPolicy in the database's namespace hangs a client without a log line (`cnpg-postgres`).
- **`kagent.localhost` returns a login loop or 500:** the Secret `kagent-oauth2-proxy` is missing (`sso-secrets` Job) or the realm is not imported yet (`keycloak-sso`).
- **No workers:** `kubectl get workerpool kagent-default -n kagent` shows `readyReplicas` 0. Look at Substrate first (`substrate-platform`, `kubectl-ate`).

## How to verify

Read-only, from the install test (`course/Day1/labs/e2e/test-day1-install.sh`, step 5 and 6):

```sh
C="--context kind-platform"
kubectl $C -n argocd get applications.argoproj.io kagent-crds kagent
kubectl $C -n kagent rollout status deployment/kagent-controller --timeout=180s
kubectl $C -n kagent rollout status deployment/kagent-ui --timeout=180s
kubectl $C -n kagent get workerpool kagent-default -o jsonpath='{.status.readyReplicas}{"\n"}'
kubectl $C -n kagent get harnesses
kubectl $C -n kagent get modelconfig default-model-config -o jsonpath='{.spec.openAI.baseUrl}{"\n"}'   # must name agentgateway-proxy
```

Render without a cluster: `helm template platform course/platform/apps -f course/platform/platform-lock.json --set repoURL=http://example/platform.git | grep -A3 'name: kagent$'`. A change is `TESTED` only after `task test` (or `test-fresh`) and a dated record in `research/dry-runs/` (`course-lab-testing`).
