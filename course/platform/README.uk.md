# Platform repo (основа шаблону курсу)

> Переклад з `README.md` (англійською). Команди, шляхи та назви ресурсів ідентичні.

Один записаний прогін з нуля встановив усе з таблиці нижче, увів `learner` в ArgoCD, UI kagent і UI agentgateway через Keycloak і довів тестовий Agent до Ready: 44 checkpoints пройдено, жоден не впав, один пропущено. Не перевірено: Codespace, Platform repo на GitHub. П'яти компонентів Platform у цьому репозиторії ще немає: cert-manager, OTel Collector, Langfuse, agentevals і CI runner.
English: [README.md](README.md). Рішення: ADR-0002, ADR-0003, ADR-0004, ADR-0005, ADR-0008, ADR-0009.

Ця тека — вміст **Platform repo** слухача. ArgoCD встановлює з неї Platform (**Production install**). Вона стане шаблонним репозиторієм курсу, коли в ній будуть усі компоненти Platform; доти вона живе тут.

## Що вона встановлює сьогодні

| Wave | Application | Що це |
|---|---|---|
| 0 | `namespaces`, `kagent-crds`, `substrate-crds`, `cnpg-operator`, `gateway-api-crds`, `agentgateway-crds`, `keycloak-operator` | namespaces, CRD, оператори |
| 1 | `substrate-bootstrap`, `sso-secrets` | Job, що створює 5 CA pools Substrate, JWT pool, `actor-id-ca-certs`, ConfigMap `ate-api-authentication` і облікові дані RustFS; Job, що створює OIDC client secrets, cookie secrets і пароль learner. Обидва створюють лише те, чого ще немає |
| 2 | `substrate-podcert`, `postgres` | pod-certificate controller; три CloudNativePG Cluster (`kagent-pg`, `substrate-pg`, `keycloak-pg`), upstream setup SQL і чотири Secrets із рядками підключення |
| 3 | `trust-bundle-gate`, `keycloak` | чекає, доки три trust bundles pod-certificate стануть live; Keycloak і realm `platform` (користувач `learner`, група `platform-admins`, один client на кожен UI) |
| 4 | `substrate-atelet` | агент на вузлі |
| 5 | `substrate` | control plane Substrate, його gateways і RustFS (bucket `ate-snapshots`) |
| 6 | `kagent`, `agentgateway` | kagent із WorkerPool `kagent-default`, трьома типовими Harness і oauth2-proxy перед його UI; контролер gateway |
| 7 | `agentgateway-routes`, `ingress` | Gateway `agentgateway-proxy`, backend `llm` з маршрутом до обраного провайдера моделі та UI agentgateway за oauth2-proxy; Gateway `platform-ingress` з одним маршрутом на кожен UI |

Перед ArgoCD `bootstrap.sh` встановлює в кластері **Gitea** і надсилає туди цю робочу теку. ArgoCD читає Platform repo звідти, якщо ви не задали `PLATFORM_REPO_URL`.

**Ще немає в цьому репозиторії**: cert-manager, OTel Collector, Langfuse, agentevals, self-hosted CI runner, keycloak-config-cli, dev container для Codespaces і digests образів у lock-файлі (він фіксує лише версії та digests чартів). S3 store — це RustFS із чарту `substrate`; Langfuse ним ще не користується.

## Вхід: `http://<name>.localhost:8080`

kind відображає порт `8080` вашої машини на Gateway `platform-ingress`. Браузер резолвить будь-яке ім'я `*.localhost` на вашу власну машину, тож нічого додавати в `/etc/hosts` і тримати запущений port-forward не потрібно.

| Адреса | Що | Вхід |
|---|---|---|
| `http://argocd.localhost:8080` | ArgoCD | **Log in via Keycloak** (Dex в ArgoCD питає Keycloak); `platform-admins` — адміністратори ArgoCD |
| `http://kagent.localhost:8080` | UI kagent | Keycloak, через oauth2-proxy |
| `http://agentgateway.localhost:8080` | адмін-UI agentgateway | Keycloak, через oauth2-proxy |
| `http://keycloak.localhost:8080` | Keycloak | адмін-консоль використовує Secret `keycloak/keycloak-initial-admin` |
| `http://gitea.localhost:8080` | Gitea, Platform repo | користувач `platform`, Secret `gitea/gitea-admin`; не на SSO |

Один користувач для трьох входів через SSO: `learner`. Пароль створюється в кластері:

```bash
kubectl --context kind-platform get secret platform-realm-secrets -n keycloak -o jsonpath='{.data.LEARNER_PASSWORD}' | base64 -d
```

Дві речі, які варто знати:

- **Pods не можуть користуватися адресою `.localhost`.** Усередині кластера Keycloak — це `http://keycloak-service.keycloak.svc:8080`. Токени завжди містять публічного видавця `http://keycloak.localhost:8080/realms/platform`; oauth2-proxy і Dex налаштовано з обома адресами.
- **Сам контролер kagent досі приймає неавтентифіковані виклики** (`config.server.auth.mode: insecure`). SSO захищає лише шлях через UI. Перемикання контролера на `trusted-proxy` і закриття прямого шляху через NetworkPolicy — крок Дня 3; його не запускали, бо kagent CLI `v1.0.1` не вміє надсилати токен.

## Модель: один провайдер через gateway

Кожен агент викликає `http://agentgateway-proxy.agentgateway-system.svc.cluster.local/v1`. kagent завжди говорить із gateway через OpenAI chat API. Gateway додає ключ і пересилає запит провайдеру; для Anthropic і Gemini він ще й перекладає запит. Тому в `ModelConfig` стоїть провайдер `OpenAI` і не названо жодного Secret. У gateway один `AgentgatewayBackend` з ім'ям `llm` (анотація `platform/provider`) для провайдера, обраного під час bootstrap, і один маршрут до нього.

| Провайдер | `LLM_PROVIDER` | Змінна ключа | Модель за замовчуванням | Хост |
|---|---|---|---|---|
| Ollama Cloud | `ollama` | `OLLAMA_API_KEY` | `gpt-oss:120b` | `ollama.com` |
| OpenAI | `openai` | `OPENAI_API_KEY` | `gpt-5.4-mini` | власний хост OpenAI |
| Anthropic | `anthropic` | `ANTHROPIC_API_KEY` | `claude-haiku-5-5` | власний хост Anthropic |
| Google AI Studio | `gemini` | `GEMINI_API_KEY` | `gemini-2.5-flash` | власний хост Google |
| OpenRouter | `openrouter` | `OPENROUTER_API_KEY` | `openai/gpt-oss-120b` | `openrouter.ai`, префікс шляху `/api/v1` |

Таблиця — це `model.providers` у `apps/values.yaml`. Ollama Cloud не має безкоштовного тарифу (найдешевший план — $20 на місяць); решта чотири беруть плату за використання.

**Який провайдер використовується.** `LLM_PROVIDER` обирає одного. Без нього `bootstrap.sh` бере перший знайдений ключ у порядку таблиці вище: спершу у вашій оболонці, потім в env-файлі (`ENV_FILE=/path/to/.env`, за замовчуванням `.env` у цій теці; див. `.env.example`; Git його ігнорує, і `push-to-gitea.sh` його не передає). `LLM_MODEL` замінює модель за замовчуванням. Ключ потрапляє в Secret `llm-secret` (ключ `Authorization`) у `agentgateway-system` і ніколи не потрапляє в Git. Без жодного ключа Platform встановиться, але жоден агент не дістанеться до моделі.

```bash
LLM_PROVIDER=gemini ./bootstrap/bootstrap.sh        # or: LLM_PROVIDER=gemini task up
LLM_PROVIDER=openai LLM_MODEL=gpt-5.4 ./bootstrap/bootstrap.sh
```

Інша модель того самого провайдера: задайте `LLM_MODEL` і запустіть bootstrap ще раз (або змініть `model.name`, далі `task push`). Інший провайдер: запустіть bootstrap ще раз з його ключем і `LLM_PROVIDER`.

Observed 2026-12-06 (Ollama Cloud): з ключем тестовий Agent відповів кодовим словом через gateway (checkpoint `6-chat`); без ключа той самий запит отримує `401 Unauthorized` від Ollama Cloud. Tool calling і streaming не перевіряли.

Observed 2026-12-07 на запущеному кластері kind `platform` (macOS arm64), один короткий чат на провайдера через gateway:

| Провайдер | Результат |
|---|---|
| Ollama Cloud | HTTP 200, відповів |
| Google AI Studio | HTTP 200, відповів |
| OpenRouter | HTTP 200, відповів |
| OpenAI | маршрут дійшов до OpenAI; на тестовому акаунті не було кредитів (HTTP 429 `insufficient_quota`): відповідь **не** спостерігали |
| Anthropic | маршрут дійшов до Anthropic; тестовий ключ був недійсний (HTTP 401 `invalid x-api-key`): відповідь **не** спостерігали |

ID моделей за замовчуванням для OpenAI, Google і OpenRouter бачили в списку моделей кожного провайдера 2026-12-07; `claude-haiku-5-5` не звіряли. Повний тест встановлення після цієї зміни не перезапускали; його останній прогін (50 PASS) ішов з Ollama Cloud.

## Структура

| Шлях | Вміст |
|---|---|
| `platform-lock.json` | єдиний lock-файл: kind, ArgoCD, Keycloak, версії та digests чартів, допоміжні образи, контрольні суми `kubectl-ate` і kagent CLI, порт хоста |
| `kind/` | конфігурація кластера (Kubernetes 1.37, без feature gates, порт хоста 8080) і запасний варіант для 1.35 |
| `bootstrap/bootstrap.sh` | єдині імперативні кроки: кластер, proxy ARP, ArgoCD і його налаштування SSO, Gitea, Secret із ключем провайдера, кореневий Application |
| `bootstrap/push-to-gitea.sh` | знову надсилає робочу теку в Gitea, коли ви змінили файл |
| `bootstrap/install-kubectl-ate.sh` | встановлює на вашу машину закріплений `kubectl-ate` із перевіркою контрольної суми |
| `bootstrap/install-kagent-cli.sh` | встановлює закріплений kagent CLI (checksum з lock-файлу) |
| `bootstrap/kagent-cli.sh` | виконує одну команду kagent CLI через port-forward до контролера kagent |
| `Taskfile.yml` | короткі назви для перелічених скриптів: `task up`, `task status`, `task urls`, `task push`, `task test`; kagent CLI (`task agents`, `task chat`, `task sessions`) і встановлення закріплених інструментів (`task install`). Taskfile у корені репозиторію запускає їх звідти |
| `apps/` | app-of-apps: один ArgoCD `Application` на компонент, упорядковані за sync wave; версії беруться з lock-файлу |
| `components/` | те, на що вказують Applications, коли це не upstream-чарт |

## Як користуватися

```bash
# from this folder; tools: ../Day1/PREREQUISITES.md
export OPENAI_API_KEY=...            # or OLLAMA_API_KEY, ANTHROPIC_API_KEY, GEMINI_API_KEY, OPENROUTER_API_KEY; optional: without a key the Platform installs, but no agent can reach a model
# LLM_PROVIDER=gemini                # pick the provider when more than one key is set
./bootstrap/bootstrap.sh             # or: task up
kubectl --context kind-platform get applications -n argocd -w     # or: task watch
```

Змінили щось і хочете, щоб ArgoCD це застосував: відредагуйте файл, потім `./bootstrap/push-to-gitea.sh` (або `task push`).

З власним Platform repo на GitHub: `PLATFORM_REPO_URL=https://github.com/<you>/<repo>.git ./bootstrap/bootstrap.sh`. Тоді Gitea не встановлюється. Приватний репозиторій спершу потребує облікових даних репозиторію в ArgoCD; цей шлях не запускали.

Усе встановлення перевіряє [`../Day1/labs/e2e/test-day1-install.sh`](../Day1/labs/e2e/test-day1-install.sh).

## Правила

- Ключ провайдера потрапляє в кластер із вашої оболонки (`llm-secret` у `agentgateway-system`). У Git його немає ніколи.
- Паролі баз даних, OIDC client secrets, cookie secrets і пароль learner створюють усередині кластера Jobs. У Git їх немає ніколи.
- Ніколи не видаляйте Secrets із CA pools, щоб «полагодити» sync: кожна підписана ними ідентичність перестане працювати. Ротація — тема Дня 4.
- Realm створюється один раз. `KeycloakRealmImport` не оновлює наявний realm, тож пізніша зміна `components/keycloak/templates/realm.yaml` не впливає на Platform, що вже працює.
- Усе працює на простому http на `127.0.0.1`. Не відкривайте порт 8080 у мережу: cookies не мають позначки Secure, і TLS немає.
- Версія змінюється лише в `platform-lock.json` і лише з датованою пропозицією (правило pin курсу).

## Використані джерела

- Кроки bootstrap: `solo-io/substrate-book-src` `scripts/setup-kind.sh` (Apache-2.0), переписані як Job.
- `components/postgres/files/kagent-setup.sql`: kagent `v1.0.1` `go/core/pkg/postgressetup/setup.sql` (Apache-2.0), без змін.
- `components/postgres/files/substrate-setup.sql`: `kagent-dev/substrate` `v1.0.1` `pkg/postgressetup/setup.sql` (Apache-2.0), без змін (не змінювався від `v1.0.0`).
- Keycloak Operator: `keycloak/keycloak-k8s-resources` версії `26.8.2`, використаний як віддалена kustomize-база.
- oauth2-proxy перед UI kagent: subchart, який постачає чарт kagent `1.0.1`; налаштування відповідають `docs/architecture/oidc-proxy-authentication.md` у kagent.
