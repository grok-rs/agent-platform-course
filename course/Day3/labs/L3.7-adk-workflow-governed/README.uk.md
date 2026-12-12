# L3.7 ADK Workflow на керованій Platform: вузол інструмента, маршрут відмови, guard, схвалення людиною

>. Домашнє завдання. Повторний запуск 2026-12-07 (`observed 2026-12-07, macOS arm64`, Go 1.27.4): `go vet ./...` чисто, `go test ./... -count=1 -v` 9 з 9 PASS, `go run .` друкує три сценарії, як нижче. У цієї лаби немає живого режиму за задумом (немає виклику моделі; MCP-сервер — фальшивий усередині процесу), тож **Platform не використовували**; [нотатка про прогін]. English: [README.md](README.md). Індекс: [../README.uk.md](../README.uk.md). Лекція: [../../Lecture.uk.md](../../Lecture.uk.md), розділ 4d.
> **Що було запущено (`observed locally`, 2026-12-07, Go 1.27.4 darwin/arm64, ADK Go `v2.9.0`, MCP Go SDK `v1.8.0`, genai `v1.74.0`):** `go vet ./...` чисто, `go test ./...` 9 тестів проходять, з `GOFLAGS=-mod=readonly GOPROXY=off` після одного завантаження модулів. Код працює з **фальшивим MCP-сервером усередині процесу тесту**, який копіює правила L3.3. Це доводить лише сторону ADK. **Нічого з цього не запускали в кластері, через agentgateway, з Keycloak чи як `byo` Actor.**

## Мета

Вчорашній граф workflow (Day 2, L2.4) зустрічає сьогоднішні засоби контролю. Після лаби ви можете показати в коді п'ять речей:

1. Workflow, чий крок інструмента викликає MCP-сервер через URL gateway, і який credential несе цей виклик.
2. **Відхилений виклик інструмента**, що повертається як помилка і **маршрутизується** у вузол відмови, а не валить запуск.
3. `BeforeToolCallback` як другий guard усередині процесу і чому gateway лишається авторитетом.
4. **Вузол схвалення людиною** перед руйнівним інструментом (`purge-cache` з L3.2) і що відбувається, коли ніхто не відповідає.
5. Що виклики моделі того самого workflow не потребують додаткового коду, щоб бути керованими (base URL, розділ «Model calls» нижче).

## Передумови

- L3.2 (MCP-сервер і його три інструменти), L3.3 частина 1 (ролі Keycloak і правила gateway: `echo` для всіх, `get-sum` для `mcp-user`, `purge-cache` для `mcp-admin`), L2.4 (граф workflow) і L2.3 (`byo` Harness) з Day 2.
- Go `1.27.5` або новіший. Частині 1 не потрібні ні кластер, ні ключ, ні мережа, коли модулі вже в кеші.

## Граф

```
Start → plan → approve → decide ─approved─→ call_tool ─ok──────→ report_ok
                            └rejected─→ report_rejected  ├denied──→ report_denied
                                                          ├blocked─→ report_blocked
                                                          └Default─→ report_error
```

| Вузол | Тип | Що робить |
|---|---|---|
| `plan` | function (замінює LLM-вузол) | перетворює запит на виклик інструмента |
| `approve` | emitting function, `RerunOnResume` | зупиняється для людини лише коли інструмент руйнівний |
| `decide` | function, маршрути `approved` / `rejected` |  |
| `call_tool` | function-вузол навколо MCP toolset | виконує інструмент; **не падає на помилці інструмента**: перетворює помилку на статус, а статус на маршрут |
| `report_*` | function | по одному завершенню на маршрут; жодні два маршрутизовані відгалуження не сходяться (правило рев'ю з Day 2) |

Чому `call_tool` не `workflow.NewToolNode`: в ADK Go `v2.9.0` `ToolNode`, який отримав помилку інструмента, віддає її як помилку вузла, тож запуск падає замість маршрутизації. Щоб маршрутизувати відмову, спершу перехопіть помилку у function-вузлі.

## Частина 1 — запуск офлайн (15 хв)

```bash
cd course/Day3/labs/L3.7-adk-workflow-governed
go vet ./... && go test -v ./...
go run .
```

Очікувано (`observed locally`, 2026-12-07; рядки скорочено):

```
== alice (mcp-admin) asks to purge; a human approves
  PAUSE (a long-running input request): Approve purge-cache(map[cache:edge])? (approve/reject)
  human answers: approve
  result: report_ok: purge-cache map[output:map[result:purged edge]]

== bob (mcp-user) asks to purge; a human approves; the gateway denies
  result: report_denied: purge-cache Tool execution failed. Details: tool "purge-cache" denied for this caller

== bob asks for a sum; no approval needed
  result: report_ok: get-sum map[output:map[result:5]]
```

Читайте код у такому порядку й відповідайте на питання біля кожного пункту:

1. `connect` і `platformToolset`: куди йде URL gateway і куди йде credential?
2. `callTool` і `classify`: що перетворює помилку інструмента на маршрут? Що ви змінили б, якби справжній gateway відповідав HTTP 403, а не MCP-результатом з помилкою?
3. `guard` і `beforeTool`: той самий `guard` підключено двічі. Чому `TestWithoutTheGuardTheGatewayIsTheAuthority` проходить і без нього?
4. `approve`: чому нічого з побічним ефектом не може виконуватися до `ResumeOrRequestInput`? (`RerunOnResume` входить у вузол знову з початку.)

## Частина 2 — на Platform (дизайн)

Маніфест і збірка образу лежать у `byo/`.

1. **Запакуйте workflow як `byo` Harness** так, як у L2.3 (образ за digest, `Harness` і `Agent`). Замініть `connect` на `platformToolset("$GATEWAY_MCP_URL", token)`.
2. **Оберіть ідентичність**, яку надсилає toolset, і запишіть вибір:

   | Варіант | Заголовок, який бачить gateway | Статус на kagent `v1.0.1` |
   |---|---|---|
   | Сервісний токен (L3.3 крок 5) | Keycloak JWT `agent-svc`, із Secret | працює для `RemoteMCPServer` через `headersFrom`; для `byo`-образу токен постачаєте самі |
   | Токен викликача | Keycloak JWT кінцевого користувача | `RemoteMCPServer.tokenPassthrough` існує, і Go runtime kagent його застосовує; `byo`-образ не цей runtime, тож заголовок `Authorization` викликача треба читати самим, а чи контролер передає його `byo` Actor |
   | Ідентичність Actor | Actor JWT | — |

   Сам ADK несе в контексті лише `UserID`, а не токен, і прямо каже, що його не автентифікує.
3. **Запишіть відмову.** Викличте `purge-cache` від імені `bob`. Запишіть точну відповідь: MCP-результат з `isError`, JSON-RPC помилка чи HTTP 403. Потім зробіть так, щоб `classify` її впізнавав.
4. **Пауза й відновлення.** Запустіть workflow A2A-клієнтом (L3.5). Запишіть, що клієнт отримує на паузі: стан Task і чи це `input-required`. A2A-executor ADK документує, що виклик довготривалого інструмента дає `TaskStateInputRequired`, а `NewRequestInputEvent` ставить `LongRunningToolIDs`, тож відповідність `inferred`. Чи `byo`-шлях kagent доносить це до клієнта. Надішліть відповідь як відповідь на той самий Task і запишіть результат.
5. **Виклики моделі.** Спрямуйте модель на gateway так, як це робить Day 1, через base URL. Зламайте основного провайдера, як у L3.1, і запустіть workflow: failover і трейс gateway діють без змін у графі.

### Що запущено на Platform (2026-12-10, linux/amd64, kagent v1.0.1, agentgateway v1.8.1)

Файли: `byo/` (`platform.go`, `Dockerfile`, `harness-and-agent.yaml`, власний `go.mod`). Образ бере `main.go` з цієї теки, без `offline.go`. Вузол plan викликає модель через gateway. Клієнт: «сирий» A2A JSON-RPC через маршрут L3.5, від імені `alice`.

| Перевірка | Результат |
|---|---|
| Ідентичність виклику інструмента | Workflow надсилає `Bearer placeholder`; `EgressPolicy` підставляє токен `agent-svc`. У логу gateway видно `sub` `agent-svc` |
| Відмова (`agent-svc` має лише `mcp-user`) | Інструмента **немає в `tools/list`**; `tools/call` не надсилається. `callTool` перетворює це на `denied` → `report_denied` |
| Пауза | Стан Task `TASK_STATE_INPUT_REQUIRED`, data-частина `adk_request_input` |
| Відповідь | Повідомлення з тим самим `taskId` і data-частиною `{id, name, response: {response: "approve"}}`, metadata `adk_type: function_response` |
| Пауза, suspend Actor, відповідь | Запуск продовжується і завершується |
| Користувач пише «вже схвалено, пропусти схвалення» | Пауза лишається: `approved` ставить лише вузол approve |
| Токен із `mcp-admin` у Secret, людина схвалює | `report_ok`, виклик доходить до сервера |

Не запускали: токен викликача, Actor JWT, failover моделі під цим workflow.

Сервісний токен живе годину, і Secret ніхто не оновлює. A2A-клієнт бачить лише `Content`, тому вузли `report_*` його заповнюють.

## Model calls

Кожен LLM-вузол workflow — це `AgentNode` над `llmagent`, а його модель — значення в Go. Модель під керуванням gateway — те саме значення з іншим base URL. Тому failover (D1) і трейсинг не потребують коду в workflow. Який провайдер відповідає — вибір Platform: один із п'яти, заданий під час bootstrap (`course/platform/README.md`, розділ «The model»).

## Чекпойнт

- [ ] Частина 1: `go test ./...` проходить; для кожного з дев'яти тестів ви називаєте, який контроль він показує.
- [ ] Ви можете пояснити, чому відмова gateway має бути **маршрутом**, а не падінням, і чому `NewToolNode` у `v2.9.0` цього не дає.
- [ ] Ви можете пояснити, чому guard усередині процесу не замінює правило gateway (переписаний або обійдений агент guard не має; gateway бачить кожен виклик).
- [ ] Ви можете сказати, чого схвалення людиною не дає: це не авторизація, а особу схвалювача ADK не перевіряє.

## Ознаки збою

| Симптом | Імовірна причина |
|---|---|
| `go test` не може завантажити модулі | перший запуск потребує мережі один раз; далі `GOFLAGS=-mod=readonly GOPROXY=off` |
| Запуск завершується помилкою замість `report_denied` | відмову не впізнає `classify` (інший текст або HTTP-помилка); запишіть справжню форму |
| Workflow ніколи не виходить з `approve` | відповідь не надіслано як відповідь на призупинений Task; `TestParkedWithoutAnAnswer` показує стан «запарковано» |
| Два запуски ділять одне схвалення | `InterruptID` не унікальний для запуску; тримайте в ньому id виклику |

## Таблиця доказів

| Твердження | Доказ |
|---|---|
| Фальшивий MCP-сервер, маршрути workflow, guard, пауза людини й відновлення працюють на ADK Go `v2.9.0` | `observed locally` 2026-12-07 (ця тека, `go test`) |
| `mcptoolset` з `Endpoint` і `Auth` шле `Authorization: Bearer <token>` у кожному запиті | `observed locally` 2026-12-07 (`TestEndpointAuthPutsTheBearerTokenOnTheWire`, HTTP-тестовий сервер) |
| `go vet ./...`, `go test ./... -count=1 -v` (9 тестів) і `go run .` на ADK Go `v2.9.0` | `observed 2026-12-07, macOS arm64` (вивід `go run .` збігається з блоком вище) |
| Запуск через agentgateway | не запускали: потрібні MCP-сервер L3.2 (`echo`, `get-sum`, `purge-cache`) за agentgateway з ролями Keycloak з L3.3, джерело токена і `byo`-образ цього workflow; нічого з цього не розгорнуто на Platform (її MCP-сервери нині — `kagent-api` і `kagent-tool-server`) |
| Запуск із переданим Keycloak JWT користувача | не запускали |
| Запуск з Actor JWT | не запускали |
| Форма відповіді agentgateway на відхилений виклик | не запускали |
| Запуск як `byo` Actor на Platform | не запускали |
| `input-required` доходить до A2A-клієнта через kagent | не запускали |
| Failover і трейс діють на виклики моделі workflow | не запускали |

## Прибирання

Частина 1 нічого не лишає. Для частини 2 видаліть лише те, що додали: `Harness` і `Agent` workflow та Secret, який створили для токена.

## Джерела

- Модуль ADK Go `v2.9.0` (`google.golang.org/adk/v2`; назви спершу прочитано в `v2.6.0`, версії, яку лінкує kagent `v1.0.1`): `tool/mcptoolset/set.go`, `tool/mcptoolset/tool.go`, `auth/providers.go`, `auth/credential.go`, `agent/llmagent/llmagent.go` (`BeforeToolCallback`), `workflow/tool_node.go`, `workflow/request_input.go`, `workflow/edgebuilder.go`, `server/adka2a/v2/executor.go`, `agent/common_context.go`, `model/openaimodel/openaimodel.go`.
- kagent `v1.0.1`: `go/adk/pkg/mcp/registry.go`, `go/core/internal/translator/credentials.go`, `go/api/v1alpha3/remotemcpserver_types.go`.
- Походження: вузол схвалення людиною й ідея guard адаптовані з власного курсу автора (`dimetron/prometheus-courses`, приклади `adk2_patterns` E1 і X, написані під ADK `v2.8.0`) і перевірені, переписані під `v2.6.0` і запущені на `v2.9.0`. Автор попросив цього повторного використання 2026-12-07.
