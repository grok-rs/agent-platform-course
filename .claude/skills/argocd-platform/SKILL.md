name: argocd-platform
description: Apply Argo CD best practices when changing the Platform under course/platform. Use when adding or changing an ArgoCD Application or a Platform component, reviewing the app-of-apps, sync waves, hooks or secrets, replacing a hook Job with an operator, or when asked "does this follow Argo CD best practices".

# Argo CD in the Platform

Source of the rules: `references/best-practices.md` (official docs, `stable`, read 2026-12-07). The repo's own constraints win where they differ: `AGENTS.md`, ADR-0002, ADR-0008 (pins), ADR-0009 (Substrate bootstrap). Read the newest `review/ARGOCD-BEST-PRACTICES-REVIEW-*.md` for the current state of the Platform against these rules.

Never change a pin, add a component or replace a decided mechanism without a dated proposal and Dmytro's approval.

## Which skill covers which Application

Every Application has one skill that says how the component is installed here, how to change its configuration, what bites, and how to verify it. Read that skill before you touch the component. The root Application `platform`, the kind cluster, ArgoCD itself and Gitea are in `platform-foundations`; the `kubectl ate` CLI is in `kubectl-ate`.

<!-- coverage:start -->
| Application | Wave | Skill |
|---|---|---|
| `namespaces` | -1 | `platform-foundations` |
| `cert-manager` | 0 | `platform-foundations` |
| `metrics-server` | 0 | `platform-foundations` |
| `kagent-crds` | 0 | `kagent-platform` |
| `kagent` | 6 | `kagent-platform` |
| `agents` | 8 | `kagent-platform` |
| `substrate-crds` | 0 | `substrate-platform` |
| `substrate-bootstrap` | 1 | `substrate-platform` |
| `substrate-podcert` | 2 | `substrate-platform` |
| `trust-bundle-gate` | 3 | `substrate-platform` |
| `substrate-atelet` | 4 | `substrate-platform` |
| `substrate` | 5 | `substrate-platform` |
| `cnpg-operator` | 0 | `cnpg-postgres` |
| `postgres` | 2 | `cnpg-postgres` |
| `gateway-api-crds` | 0 | `agentgateway-platform` |
| `agentgateway-crds` | 0 | `agentgateway-platform` |
| `agentgateway` | 6 | `agentgateway-platform` |
| `agentgateway-routes` | 7 | `agentgateway-platform` |
| `agents` | 8 | `kagent-platform` |
| `ingress` | 7 | `agentgateway-platform` |
| `keycloak-operator` | 0 | `keycloak-sso` |
| `sso-secrets` | 1 | `keycloak-sso` |
| `keycloak` | 3 | `keycloak-sso` |
| `clickhouse-operator` | 1 | `langfuse-selfhost` |
| `observability` | 6 | `langfuse-selfhost` |
| `langfuse` | 7 | `langfuse-selfhost` |
| `otel-collector` | 7 | `otel-collector` |
| `harnesses` | 7 | `kagent-platform` |
| `tailscale-operator` | 1 | `tailscale-addon` |
| `tailscale` | 8 | `tailscale-addon` |
<!-- coverage:end -->

`tailscale-operator` and `tailscale` are optional: they exist only when `tailscale.enabled` is true. `harnesses` is optional too (`harnesses.piGo.enabled` or `harnesses.claude.enabled`). The coverage script renders with both on.

A new Application is not done until it has a row here and its skill names it. `scripts/check-skill-coverage.sh` renders the app-of-apps and fails on an Application without a row, a row without a skill, a skill that never names its Application, or a row for an Application that is gone. Run it after any change to `course/platform/apps/templates/`.

## Checklist when you change `course/platform`

1. **Pin every source.** A chart is `targetRevision: "<exact version>"` from `platform-lock.json`; a remote kustomize base uses `?ref=<tag>`; an image uses a tag from the lock file, never `latest`. Why: a floating upstream changes what a Git revision means. (best_practices, "immutable manifests")
2. **One Application per component, one wave per dependency.** Put CRDs and operators before the CRs that use them, and namespaces before everything. Waves are integers, default 0, negative allowed; Argo waits 2 s between waves. (sync-waves)
3. **Waves between Applications need the Application health check** in `argocd-cm` (`bootstrap/argocd-cm-patch.yaml`). Argo removed that check in 1.8. It must also report `Progressing` while the child's sync operation is running, or a wave can move on while a hook Job is still running. (health, cluster-bootstrapping)
4. **Keep the sync policy uniform** via `platform.sync`: `automated` + `selfHeal`, `ServerSideApply=true`, `retry`. `prune: false` only where deleting loses data (CRDs, databases, namespaces), and say why in a comment. (sync-options)
5. **Protect data from Application deletion too.** `prune: false` does not stop `resources-finalizer` from deleting resources when the Application is deleted. Put `argocd.argoproj.io/sync-options: Delete=false` (and `Prune=false` or `Prune=confirm`) on CRDs, Namespaces and database `Cluster` objects. (sync-options)
6. **Hooks are idempotent and bounded.** Every hook Job: `hook-delete-policy: BeforeHookCreation`, `backoffLimit`, **`activeDeadlineSeconds`**, no unbounded `until` loop. A hook that never ends blocks the sync, and every later wave. (sync-waves, helm "Hook Tips")
7. **A hook only runs when a sync runs.** Hook resources are not part of the diff, so changing only a Job's script does not make the Application `OutOfSync`. Put the script in a ConfigMap (tracked, like `components/substrate-bootstrap/templates/script.yaml`) so a script change triggers a sync. (inferred from sync-waves; verify with `kubectl diff`)
8. **Secrets never go in Git, and Argo never needs them.** Create them on the destination cluster (operator or hook) and keep them untracked, so prune cannot touch them. Pin chart-generated random values, or `OutOfSync` forever. (secret-management, helm "Random Data")
9. **Fields a controller owns go in `ignoreDifferences`** (and `RespectIgnoreDifferences=true` if sync would overwrite them): HPA replicas, webhook `caBundle`, operator-defaulted CR fields. None exist in the repo today. (diffing, sync-options)
10. **Namespaces: one place.** `CreateNamespace=false` is deliberate; `components/namespaces` owns them, at the first wave. Do not also `kubectl create namespace` in a script for a namespace listed there. (sync-options)
11. **Custom health for CRs Argo does not know** (Keycloak, KeycloakRealmImport today). A CR without a health check is `Healthy` the moment it exists, so the next wave starts too early. (health)
12. **App-of-apps is an admin tool.** Whoever can push to the Platform repo can create an Application in any Project. Keep every Application's `project` visible in review. `default` Project is accepted for the local learner cluster only. (cluster-bootstrapping)
13. **Revision.** The root tracks `HEAD` or `main` on purpose (the learner edits and pushes). If you need a frozen install, pass a commit SHA as `PLATFORM_REPO_REVISION`. (cluster-bootstrapping, best_practices)
14. **Leave room for controllers.** Do not put `replicas` in Git for anything an autoscaler or operator manages. (best_practices, "Leaving room for imperativeness")
15. **Update the component's skill in the same change.** Add or correct the row in the table above and the skill's own tables, then run `scripts/check-skill-coverage.sh`. A skill that describes last week's values is worse than none.

## Prefer declarative operators over Jobs and shell

A hook Job is the last resort. Before writing one, check the table. Versions are from `helm show chart` on 2026-12-07; none is in `platform-lock.json` yet, so adding one needs a pin proposal.

| Need | Declarative option | When a Job is still fine |
|---|---|---|
| Generated passwords, keys, cookie secrets (created once, never rotated by sync) | External Secrets Operator 2.15.0: `Password` (or `ClusterGenerator`) + `ExternalSecret` with `dataFrom[].sourceRef.generatorRef` and `refreshPolicy: CreatedOnce` | Never needed for this; only if ESO is rejected as a new component |
| A value derived from other secrets (DSN, `Basic base64(pk:sk)`) | `ExternalSecret` `target.template` | - |
| Copy a Secret to another namespace | ESO `SecretStore` with the `kubernetes` provider (`remoteNamespace`) + `ExternalSecret`, or `PushSecret` | - |
| A database, a schema, a login role | CloudNativePG `Database` (`schemas`) and `Cluster.spec.managed.roles` (`passwordSecret` is `kubernetes.io/basic-auth`, `inRoles`) | Default privileges (`ALTER DEFAULT PRIVILEGES`) and `REVOKE` have no CR: a SQL-only Job without `kubectl` is acceptable |
| Realm, clients, users | Keycloak Operator `Keycloak` + `KeycloakRealmImport` (import once) | Day-2 realm changes need `keycloak-config-cli`; not built |
| Restart a Deployment when a Secret or ConfigMap changes | Stakater Reloader 2.2.21 annotation; or the Helm chart's checksum annotation | - |
| Argo CD's own config (`argocd-cm`, `-rbac-cm`, `-cmd-params-cm`) | Values of the `argo/argo-cd` chart (10.20.2 = Argo CD v3.6.3 when read; the pin is now v3.6.4, check the chart version in `platform-lock.json`) or a kustomize overlay, applied once by the bootstrap and then owned by an `argocd` Application | The very first install (Argo cannot install itself) |
| Git server for the Platform repo | Gitea chart 12.7.0 (`gitea.admin.existingSecret`) | The first apply and the first push (Argo cannot install the server it reads from) |
| Object-store bucket | Nothing declarative for RustFS was found. Reuse one bucket with prefixes (Langfuse supports per-upload `bucket` and `prefix`), or keep a bucket-init Job like the Substrate chart's own | A single `aws s3api create-bucket` Job, no `kubectl`, with `activeDeadlineSeconds` |
| Pre-seeded CA pools in Substrate's own format | none: `kubectl-ate admin make-ca-pool` is the only producer | Yes, keep the Job; bake the CLI into an image, do not `curl` at run time |
| Wait for something outside Git (trust bundles live) | none | Yes: a read-only PostSync/Sync gate Job, bounded |
| A key from the learner's shell (`OLLAMA_API_KEY`) | none | Yes: `bootstrap.sh` writes it, never Git |

If a Job must stay: small, one purpose, no `kubectl apply` of Secrets that an operator could own, script in a ConfigMap, `activeDeadlineSeconds`, image pinned from the lock file.

## How to verify (nothing here proves a cluster run)

Render, no cluster needed:

```bash
cd course/platform
helm template platform apps -f platform-lock.json --set repoURL=http://example/platform.git > "$TMPDIR/apps.yaml"
grep -c '^kind: Application' "$TMPDIR/apps.yaml"
# each component chart renders on its own
helm template t components/<name> --set image=x --set toolsImage=x --set postgresImage=x --set oauth2ProxyImage=x --set kubectlAte.version=v1 >/dev/null
```

On a running cluster (the `argocd app diff` equivalents, no `argocd` CLI needed):

```bash
CTX=kind-platform
kubectl --context $CTX get applications -n argocd                       # SYNC STATUS and HEALTH STATUS
kubectl --context $CTX get application <name> -n argocd -o jsonpath='{.status.sync.status} {.status.health.status} {.status.operationState.phase}{"\n"}'
kubectl --context $CTX get application <name> -n argocd -o json | jq '.status.resources[] | select(.status != "Synced")'   # what differs
helm template <name> course/platform/components/<name> <values> | kubectl --context $CTX diff -f -    # rendered vs live
```

- **Synced**: the live state of every tracked, non-hook resource equals the rendered Git state (after `ignoreDifferences`). **Healthy**: every tracked resource passed its health check (built-in or custom). Here an Application is also reported `Progressing` until it is `Synced` (the custom check in `argocd-cm-patch.yaml`).
- `Synced` + `Progressing` with `operationState.phase: Running` means a hook is still running.
- `OutOfSync` on an Application with `prune: false` can mean "a resource that Git no longer has is still there".
- The repo's end-to-end check is `course/Day1/labs/e2e/test-day1-install.sh` (`task test` runs it on the existing cluster, `task test-fresh` on a new one). It checks every expected Application is Synced and Healthy. A change is not `TESTED` until a dated run says so (`course-lab-testing`).
