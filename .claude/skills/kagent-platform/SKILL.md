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
| Worker pool | `substrateWorkerPool.create: true`, image `images.workerGvisor` from the lock file. The pool is the WorkerPool `kagent-default`. `replicas` is `workerPool.replicas` in `apps/values.yaml` (default 1), set by `bootstrap.sh` from `WORKERS` (shell or `.env`). `observed` 2026-12-10: 3 replicas Ready; an idle worker 12 to 13 Mi, a worker with a running actor 72 Mi; the worker pods have no requests or limits |
| Harnesses | `harnesses.enabled: true`; the install test expects `claude-default`, `codex-default`, `kagent-default` |
| Model | `providers.default: openAI`, `baseUrl: http://agentgateway-proxy.agentgateway-system.svc.cluster.local/v1`, `apiKeySecretRef: agentgateway-virtual-keys`, `apiKeySecretKey: default`: a virtual key of the gateway, never a provider key (`agentgateway-platform`, Virtual keys). Model name and `apiFormat` come from `apps/values.yaml` (`model.name`, else the provider's default; `model.apiFormat`). The object is the ModelConfig `default-model-config` |
| MCP servers | An Agent of the Platform names `kagent-tools`, `kagent-api-tools` or `github`: RemoteMCPServers made by `components/agentgateway` that point at the gateway's MCP listener (port 8080) and send the virtual key `mcp-bearer`. The chart's own `kagent-tool-server` and `kagent-api` (direct URLs) stay, unused by the Platform's agents |
| Telemetry | controller and every agent runtime send traces by gRPC to `otel-opentelemetry-collector.observability.svc.cluster.local:4317`; `runtimeDefaults.telemetry.captureContent: true` |
| UI | chart sub-chart `oauth2-proxy` (enabled) in front of `kagent-ui:8080`; the route `kagent.localhost` ends at `kagent-oauth2-proxy:4180`, never at the UI |
| Controller API | `kagent-controller.kagent.svc:8083`, `config.server.auth.mode` left at `insecure` |

## Rules that bite

1. **kagent always speaks the OpenAI chat API to the gateway.** A provider change is made in `apps/values.yaml` (`model.provider`, set by `bootstrap.sh` from the key it finds) and in the gateway backend, never by giving kagent a provider key. The gateway translates for Anthropic and Gemini.
2. **Never put a provider key in a ModelConfig or in Git.** The only copy is the Secret `agentgateway-system/llm-secret`, written by `bootstrap.sh` from the shell or an env file. A ModelConfig names a virtual key of the gateway (`agentgateway-virtual-keys`), which opens the gateway and nothing else.
3. **The UI is protected, the controller is not**. `trusted-proxy` is the Day 3 hardening step and was not run; the `v1.0.1` CLI cannot send a token.
4. **oauth2-proxy never uses the public URL from inside the cluster.** `x.localhost` resolves to `::1` in a pod, so discovery is off: `login-url` is the public issuer, `redeem-url` and `oidc-jwks-url` are Keycloak's Service. Keep the three in step with `access.hostPort` and `access.realm`.
5. **`cookie-secure: false` is for http on localhost only.** With TLS in front, set it back to true.
6. **`captureContent: true` puts prompts and answers on spans.** It is the learner's own data on localhost; for sensitive data set it to false and say so in the lab.
7. **The first Agent is slow.** Ready means the golden snapshot exists; the install test allows a separate timeout for it (`AGENT_READY_TIMEOUT_S`).
8. **The CLI must match the chart.** The install test skips the Session and chat checkpoints when `kagent version --client` is not `charts.kagent.version`; pass the pinned binary with `KAGENT_CLI`. Install it with `course/platform/bootstrap/install-kagent-cli.sh` (version and SHA-256 from `kagentCli` in the lock file). From a terminal, `bootstrap/kagent-cli.sh <args>` (or `task kagent -- <args>`, `task agents`, `task chat`) opens a port-forward to `svc/kagent-controller` on a free local port for one command; `KAGENT_BIN` picks the binary.

## More ModelConfigs: one per extra provider

`default-model-config` comes from the kagent chart. With more than one provider key, the `agentgateway-routes` Application also creates `<provider>-model-config` for each extra provider (provider `OpenAI`, no Secret, `baseUrl` `http://agentgateway-proxy.agentgateway-system.svc.cluster.local/<provider>/v1`); see `agentgateway-platform` rule 2. `anthropic-model-config` (OpenAI format, any Harness of type `kagent`) is not `claude-model-config` (Anthropic format, only for the Claude Harness). `observed` 2026-12-11: one turn each on `default-model-config` (Ollama Cloud), `anthropic-model-config` and `claude-model-config` on the same cluster.

## The Claude Harness (`harnesses.claude.enabled`)

Files: `components/harnesses/templates/claude.yaml`, `components/agentgateway/templates/claude.yaml`, `apps/values.yaml` (`harnesses.claude`), `bootstrap/bootstrap.sh`.

- `claude-default` comes from the kagent chart, but with `default-model-config` an Agent on it stays not Ready: `Compatible=False`, `Claude does not support ModelConfig provider "OpenAI"`.
- With an Anthropic ModelConfig that names no key the message is `Claude Anthropic requires apiKeySecret and apiKeySecretKey`. So `claude-model-config` points at the Secret `claude-gateway-key`, which holds the placeholder `held-by-agentgateway`. This does not break rule 2: the real key is only in `agentgateway-system/claude-secret`, and the gateway replaces the key the runtime sends.
- `bootstrap.sh` turns it on when it finds `ANTHROPIC_API_KEY`, independent of `model.provider`. `CLAUDE_MODEL` sets `harnesses.claude.model`.
- `anthropic.baseUrl` is the gateway without `/v1`: the Claude runtime adds `/v1/messages` itself.
- The `harnesses` Application exists when `harnesses.claude.enabled` or `harnesses.piGo.enabled` is true; each template is gated by its own flag.
- Verify: `kubectl -n kagent get agent claude` is Ready, then `task chat AGENT=claude TASK="Hi"`. A 401 from Anthropic in the answer means `claude-secret` is missing or wrong.
- An OpenAI-type backend with the route type `Messages` did not work as a substitute. An `anthropic`-type backend with `host: ollama.com` did answer `/v1/messages` with `gpt-oss:120b`, and the Claude Harness completed one turn on it; that variant is not in the Platform.

## The optional `harnesses` Application (pi-go)

Off by default (`harnesses.piGo.enabled` in `apps/values.yaml`, set by `bootstrap.sh` from `HARNESS_PI_GO=true`), wave 7, `components/harnesses`. It adds the Harness `pi-go` (`byo`, command `pi a2a`), the AgentTemplate `pi-go`, the Agent `pi-go` (from that template, with the four egress policies; added 2026-12-12, because the option otherwise installs nothing to chat with) and the EgressPolicies `github-egress`, `pi-go-tools-egress`, `pi-go-devtools-egress` and `pi-go-model-egress`. Source: the release manifest of `dimetron/pi-go`, pinned as `harnesses.piGo` in `platform-lock.json` (version, the manifest's SHA-256, the image by digest). `research/proposals/PROPOSAL-2026-12-10-pi-go-harness.md` has the run.

What differs from the release manifest: the snapshot location is `s3://ate-snapshots/pi-go/` (the manifest says `gs://`); the image comes from the lock file; the Harness sets `KAGENT_TASK_STORE_ADDRESS`, `PI_MODEL` and `PI_BASE_URL`; and there is a fourth EgressPolicy, `pi-go-model-egress`.

**Model.** kagent `v1.0.1` gives a `byo` runtime no ModelConfig, and pi-go then falls back to an Ollama on `localhost`. So the Harness names the Platform's model route itself: `PI_MODEL=openai/<the default provider's model>` (set by the app-of-apps from `model.name` or the provider's default) and `PI_BASE_URL=http://agentgateway-proxy.agentgateway-system.svc.cluster.local/v1`. `harnesses.piGo.model` (`PI_GO_MODEL` in `bootstrap.sh`) replaces the model name for every Agent on the Harness; the default provider must serve it. There is no per-Agent model on a `byo` Harness: the Agent has no `env`. No key: the gateway holds it. `modelConfig` on the AgentTemplate does not choose pi-go's model. An Agent must list `pi-go-model-egress`, or the actor cannot resolve the gateway.

`observed` on kagent `v1.0.1` with pi-go `v0.4.6` (existing cluster, default provider Ollama Cloud, `gpt-oss:120b`):

- An Agent with `template.ref: pi-go`, `harnessRef: pi-go` and `egressPolicyRefs: [pi-go-tools-egress, pi-go-model-egress]` reached Ready and answered `PONG-PIGO`; a second turn in the same Session recalled the first.
- Asked to list namespaces with its Kubernetes tool, it answered that `kubectl` is not available: the two kagent MCP servers of the AgentTemplate were not used. Why was not looked into.
- Not isolated: whether `v0.4.5` would also answer with `PI_MODEL` and `PI_BASE_URL` set (its failure on 2026-12-10 was `input was not accepted`, before any model call), and whether `v0.4.6` still needs `KAGENT_TASK_STORE_ADDRESS`. The `v0.4.6` changelog names "accept an http:// task-store address".
- `observed` 2026-12-10: deleting and recreating the Agent gives it a new UID and revision; a chat opened before that fails with `Agent does not have a ready prepared revision` (gRPC status 9) until a new Session is started.
- History of the `v0.4.5` failures: `research/proposals/PROPOSAL-2026-12-10-pi-go-harness.md`.

Other things to know: `github-egress` names the Secret `github-mcp-token`, which the Platform does not create. `kagent-tool-server` runs as a cluster-admin ServiceAccount, so an agent on this template can change the cluster. The install test requires the three chart Harnesses and accepts this one beside them.

## The Platform's own Agents and custom agents (Application `agents`, wave 8)

`components/agents`, always rendered; wave 8 because the RemoteMCPServers come from `agentgateway-routes` (wave 7). Three parts:

| Part | Files | What it makes |
|---|---|---|
| AgentBuilder | `templates/agent-builder.yaml`, `agents.agentBuilder.enabled` (default true) | Agent `agent-builder` on `kagent-default`, `default-model-config`. Its system prompt holds a short kagent reference and its rules (namespace `kagent`, kagent kinds only, no delete, no secrets). Tools, all through agentgateway: eight of `kagent-tools` (read, `k8s_apply_manifest`, `k8s_patch_resource`), all of `kagent-api-tools`, thirteen read tools of `langfuse` (observations with their filter and field schemas, metrics, scores, comments, prompts), all three of `workflow-validator`, five of `argocd` (`list_applications`, `get_application`, `get_application_resource_tree`, `get_application_events`, `sync_application`), and with `localGitea` three of `gitea` (`get_file_contents`, `get_dir_contents`, `create_or_update_file`) |
| Custom agents | `templates/custom.yaml`, folder `custom/` | every `custom/*.yaml` is applied as it is (`.Files.Get`, no Helm templating). `k8s-agent.yaml` is the example. A learner adds a file and pushes; prune is on, so removing the file removes the agent |
| Langfuse LLM connection | `templates/langfuse-llm-connection.yaml`, `agents.langfuseLlmConnection.enabled` (default true) | a ConfigMap and a PostSync Job in `langfuse` that upsert the connection `agentgateway` through Langfuse's API (`langfuse-selfhost`, rule 15). It lives in this chart because wave 8 comes after both Langfuse and the gateway |
| Demo Workflows | `templates/demo-workflow.yaml`, folder `workflows/`, `agents.demoWorkflow.enabled` (default true) | Harness `workflow` (`byo`, the course's `workflow-agent` image, `harnesses.workflowAgent.image` in the lock file) and one Agent per `workflows/*.yaml`, named after the file, with the document as `systemPrompt`: `llm-router`, `writer-critics` (copies of `course/harness/workflow-agent/examples/`) |

- **AgentBuilder can change the cluster.** `kagent-tools` is cluster-admin in the chart; the `tools` list and the prompt narrow what the model is offered, they are not a security boundary. With `gitea` it can also commit to the Platform repo, which ArgoCD applies.
- **After a save in Git, AgentBuilder verifies by itself:** it calls `sync_application` for the Application `agents` through the Argo CD MCP server, re-reads the Agent until Ready and reports the conditions and the sync status. It has no wait tool; it re-reads a few times. Its prompt no longer lets it change anything outside `kagent` with the Kubernetes tools.
- **No `{word}` in a system prompt.** The kagent runtime (ADK) reads a word in single braces as a session-state key; with an unknown key every turn fails: "failed to inject session state into instruction: state key does not exist" (YAML flow maps with spaces, `{ name: x }`, are fine). In a Helm template the double braces also need escaping.
- **AgentBuilder draws before it creates:** a Mermaid `flowchart LR` of the agent, its model and its tools through agentgateway, then the YAML.
- **Traces of a Session:** Langfuse's MCP server has no session tool; the prompt tells AgentBuilder to filter `listObservations` on `sessionId` (the kagent Session id) and group by `traceId`.
- **AgentBuilder builds workflow agents with the validator** (prompt section "Workflow agents"): read the reference tool, draw, validate, dry-run each route with `model_reply`, apply as an Agent on the Harness `workflow` (or write the bare document to `components/agents/workflows/`), then one test turn with `invoke_agent`. `observed` 2026-12-12: "ticket-triage" with three routes: valid, three dry runs with the expected nodes, Ready, a billing message answered by the billing handler; the gateway log shows five calls to `workflow-validator`. The validator image and the Harness image are one pin: move them together by rebuilding (`byo-images` in the learner repo) and changing `harnesses.workflowAgent.image`.
- **Keep the reference in the prompt in step** with `components/agentgateway` (server names, the virtual-key Secret, the gateway address) when those change.
- **`push-to-gitea.sh` replaces the repo with the working tree.** Before it pushes, it copies into the working tree every file under `components/agents/custom/` that was added or changed in Gitea after the last snapshot commit (an agent's commit), and prints "kept from Gitea: …". Nothing outside that folder is kept.
- **A bad workflow document leaves the Agent not Ready, without the reason**: after about 50 s `Ready=False`, `ActorTemplateRetrying`, "golden build failed (GoldenActorCrashed), retry N", and it keeps retrying. The validator's message is only in the actor's log. Options for checking a document before applying it: `research/notes/WORKFLOW-VALIDATION-2026-12-12.md`.
- **The upstream `workflowFrom` design is not this:** `AgentTemplate.spec.workflowFrom` exists only in kagent-dev/kagent pull request 3673 (closed, not merged; absent in `v1.0.1`, `v1.1.0-beta1` and `main` on 2026-12-11; the pinned CRD refuses the field).
- `observed` 2026-12-11: AgentBuilder created an agent with one read tool and found its trace in Langfuse; a file added to `custom/` became a Ready agent that answered, and deleting the file removed it; AgentBuilder committed `pod-watcher.yaml` through Gitea, ArgoCD created the agent, and the next `push-to-gitea.sh` kept the file; `llm-router` and `writer-critics` each answered. From scratch `observed` 2026-12-12 (install test PASS 65, FAIL 0; AgentBuilder saved and synced `cfg-reader`).

## GitHub MCP (optional, `githubMcp.enabled`)

Off by default; `bootstrap.sh` turns it on when it finds `GITHUB_TOKEN` and writes the token to the Secret `agentgateway-system/github-mcp-token` (key `Authorization`). Since 2026-12-11 the server is behind agentgateway (`components/agentgateway/templates/mcp.yaml`): backend `mcp-github`, route `/mcp/github`, and the RemoteMCPServer `github` in `kagent`, which points at the gateway. The token never reaches `kagent` or a sandbox. `components/harnesses` only adds the tool to the Agent `claude` and the AgentTemplate `pi-go`; `github-egress` there is plain GitHub egress for pi-go (git, release assets), with no credential.

History: on 2026-12-11, before the move, the direct design (token in `kagent`, EgressPolicy with `authentication`) was `observed` once: 49 tools, the Agent `claude` called `get_me`. An Agent on the pi-go Harness (`v0.4.6`) did not see MCP tools.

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
