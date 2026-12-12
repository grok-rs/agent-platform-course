name: keycloak-sso
description: Install, configure or debug Keycloak and single sign-on in the Platform under course/platform (the keycloak-operator, sso-secrets and keycloak ArgoCD Applications, ArgoCD's Dex connector and the oauth2-proxy clients). Use when changing the realm, a client, a redirect URL, the learner user, the generated secrets, or when a sign-in to ArgoCD, the kagent UI or the agentgateway UI fails.

# Keycloak and SSO in the Platform

The Keycloak version is `keycloak.version` in `platform-lock.json`; `AGENTS.md` wins on pins. Operator CR fields this repo does not set are not described here: read the CRD with `kubectl explain keycloak.spec`.

Status: `observed` on 2026-12-06: Keycloak Ready, realm import Done, three sign-ins by hand in Chrome (ArgoCD, kagent UI, agentgateway UI). Not run: another browser, the admin console, sign-out, token refresh, a changed realm file on an existing cluster. Langfuse is not behind Keycloak.

## How it is installed here

Files: `course/platform/apps/templates/wave0-foundations.yaml` (`keycloak-operator`), `wave1-3-identity.yaml`, `components/keycloak-operator/`, `components/sso/`, `components/keycloak/`, `components/postgres/values.yaml` (`keycloak-pg`), `bootstrap/argocd-cm-patch.yaml` and `bootstrap/bootstrap.sh` (ArgoCD side).

| Wave | Application | What it does |
|---|---|---|
| 0 | `keycloak-operator` | kustomize remote base `github.com/keycloak/keycloak-k8s-resources/kubernetes?ref=<version>`, namespace `keycloak`. Prune off, `Delete=false`: removing the CRDs removes Keycloak and its realm objects |
| 1 | `sso-secrets` | Sync hook Job `sso-secrets` (`components/sso`): writes every generated secret, only what is missing. Prune off: the output is not in Git |
| 2 | `postgres` | CNPG Cluster `keycloak-pg`, Secret `keycloak-pg-app` (`cnpg-postgres`) |
| 3 | `keycloak` | the `Keycloak` CR, the `KeycloakRealmImport` and the PostSync Job `argocd-sso-reload` |

**Keycloak CR:** one instance, database `keycloak-pg-rw`, `http.httpEnabled: true`, `hostname.hostname: http://keycloak.localhost:8080`, `hostname.backchannelDynamic: true`, `proxy.headers: xforwarded`, no ingress of its own (the route is in `components/ingress`). Service for pods: `keycloak-service.keycloak.svc:8080`.

**Realm `platform`** (`access.realm`): group `platform-admins`; user `learner` (`learner@platform.localhost`) in it; a `groups` mapper on every client.

| Client | Type | Used by | Redirect |
|---|---|---|---|
| `kagent` | confidential | oauth2-proxy of the kagent chart | `http://kagent.localhost:8080/oauth2/callback` |
| `argocd` | confidential | ArgoCD's Dex | `http://argocd.localhost:8080/api/dex/callback` |
| `agentgateway-ui` | confidential | oauth2-proxy in `components/agentgateway` | `http://agentgateway.localhost:8080/oauth2/callback` |
| `langfuse` | confidential | Langfuse's own Keycloak provider (`langfuse-selfhost`) | `http://langfuse.localhost:8080/api/auth/callback/keycloak` |
| `platform-cli` | public, direct access grants | a terminal and the install test | none |

**Secrets the `sso-secrets` Job writes** (32 hex characters each unless noted):

| Secret | Keys | Read by |
|---|---|---|
| `keycloak/platform-realm-secrets` | `KAGENT_CLIENT_SECRET`, `ARGOCD_CLIENT_SECRET`, `AGENTGATEWAY_CLIENT_SECRET`, `LANGFUSE_CLIENT_SECRET`, `LEARNER_PASSWORD` | the realm import, through `placeholders` |
| `kagent/kagent-oauth2-proxy` | `client-id`, `client-secret`, `cookie-secret` | kagent's oauth2-proxy |
| `agentgateway-system/agentgateway-ui-oauth2-proxy` | the same three | the agentgateway UI's oauth2-proxy |
| `argocd/argocd-sso` (label `app.kubernetes.io/part-of=argocd`) | `clientSecret` | Dex, as `$argocd-sso:clientSecret` |
| `langfuse/langfuse-keys`, `langfuse-redis`, `langfuse-ch`, `langfuse-init`, `langfuse-sso` (`client-secret`, the realm client `langfuse`); `observability/otlp-langfuse` | see `langfuse-selfhost` | Langfuse and the OTel Collector |
| `agentgateway-system/virtual-keys`, `kagent/agentgateway-virtual-keys` | one entry per gateway client; see `agentgateway-platform` (Virtual keys) | the gateway's policy `virtual-keys`; ModelConfigs and RemoteMCPServers |

**ArgoCD side** (set once by `bootstrap.sh`, not by an Application): `argocd-cm` gets `url: http://argocd.localhost:8080` and a Dex `oidc` connector with `issuer` = Keycloak's Service, `issuerAlias` = the public URL, `insecureEnableGroups: true`; `argocd-rbac-cm` maps the group `platform-admins` to `role:admin` with `scopes: [groups]`; `server.insecure: "true"`.

## Rules that bite

1. **The realm is imported once.** `KeycloakRealmImport` never updates an existing realm. Editing `realm.yaml` changes nothing on a running cluster; keycloak-config-cli does not manage it. The realm `course` (Day 3 labs) is managed: edit `components/keycloak/files/course-realm.yaml`, push, and the PostSync Job `course-realm-config` applies it. A change of a hook Job alone does not make an Application OutOfSync: start that sync by hand.
2. **The operator needs all CRDs of its release**. Use the upstream kustomization, never a hand-picked list.
3. **The Keycloak version is written twice:** the `?ref=` in `components/keycloak-operator/kustomization.yaml` and `keycloak.version` in the lock file. Change both together.
4. **No pod uses a `*.localhost` URL**. Browser endpoints are public, token and key endpoints are the Service; `backchannelDynamic: true` makes Keycloak answer both with the same public issuer. No CoreDNS change and no `/etc/hosts` entry.
5. **Every redirect URL carries the host port.** `components/keycloak/values.yaml` (`publicUrl`, `apps`) and `components/agentgateway/values.yaml` name port 8080; `access.hostPort` in the lock file is the same number. Changing the port means all of them, and a realm that already exists keeps the old redirects (rule 1).
6. **A new client needs four things:** a client in `realm.yaml`, a placeholder and a key in `platform-realm-secrets`, a Secret for the consumer in the Job, and the consumer's namespace in the Job's `$namespaces` list (the Role is rendered per namespace).
7. **A stored secret is never regenerated.** The Job reads the existing value before it makes one; do not "fix" it to always generate. The Langfuse encryption key is 64 hex characters and must not change once Langfuse has data.
8. **ArgoCD has no health check for Keycloak's CRs.** The two Lua checks in `bootstrap/argocd-cm-patch.yaml` (Keycloak `Ready`, KeycloakRealmImport `Done`) are what make wave 3 wait.
9. **Dex starts before its client secret exists.** `argocd-sso-reload` restarts `argocd-dex-server` and `argocd-server` once after the realm answers, guarded by the ConfigMap `argocd/argocd-sso-reloaded`. Delete that ConfigMap and sync the `keycloak` Application to get one more restart.
10. **Keycloak marks its cookies `Secure` on http for browsers that accept it, not for Safari** (a real Safari was not run).

## Known failures

None of these was recorded in a dry run; each is `inferred` from the files above. Confirm with the object's status or log before acting.

- **"Log in via Keycloak" fails in ArgoCD right after install:** Dex was not restarted yet. Check the Job `argocd-sso-reload` in `keycloak` and the marker ConfigMap.
- **`invalid_client` or "Invalid client credentials":** the client secret in the realm and in the consumer's Secret differ. The realm keeps the value from its first import; the fix on a learner cluster is a fresh cluster, not a new secret.
- **`Invalid parameter: redirect_uri`:** the URL the app sends is not in the client's `redirectUris` (host, port or path differs).
- **`keycloak` Application `Progressing` for minutes:** Keycloak is starting (requests 768Mi) or `keycloak-pg` is not healthy. `kubectl -n keycloak get keycloak keycloak -o jsonpath='{.status.conditions}'`.
- **`sso-secrets` Job forbidden on a Secret:** the namespace is not in `$namespaces`.

## How to verify

Read-only; none prints a secret value. From the install test (step 5b):

```sh
C="--context kind-platform"
kubectl $C -n argocd get applications.argoproj.io keycloak-operator sso-secrets keycloak
kubectl $C -n keycloak wait --for=condition=Ready keycloak/keycloak --timeout=300s
kubectl $C -n keycloak wait --for=condition=Done keycloakrealmimport/platform --timeout=300s
kubectl $C -n keycloak get secret platform-realm-secrets keycloak-pg-app
kubectl $C -n kagent get secret kagent-oauth2-proxy; kubectl $C -n argocd get secret argocd-sso
kubectl $C -n agentgateway-system get secret agentgateway-ui-oauth2-proxy
curl -s --max-time 10 http://keycloak.localhost:8080/realms/platform/.well-known/openid-configuration | jq -r .issuer   # the public issuer
```

The learner's password is printed only by `task password` in `course/platform`. Render without a cluster: `helm template t course/platform/components/keycloak --set toolsImage=x` and `helm template t course/platform/components/sso --set image=x`. A change is `TESTED` only after `task test` and a dated record in `research/dry-runs/` (`course-lab-testing`).
