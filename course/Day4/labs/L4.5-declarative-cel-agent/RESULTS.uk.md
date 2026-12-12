# L4.5: результати прогону 2026-12-10 (kind, Linux amd64, kagent v1.0.1, claude-haiku-5-5)

**Офлайн.** Go 1.27.5: `go build`, `go vet`, `go test` пройшли. Чотири документи з `examples/anti/` відхилено.

| Мій документ у `broken/` | Де впав | Повідомлення |
|---|---|---|
| `terminal-tool.yaml` | розбір | `terminal tool node emits structured output that A2A clients do not display` |
| `same-output-key.yaml` | розбір | `both write the state key "label_text"` |
| `converging-llm-routes.yaml` | побудова графа | `non-JoinNode fan-in is not yet supported` |

**У кластері.**

| Перевірка | Результат |
|---|---|
| Образ із `llm-router.yaml` | Agent `Ready` за 18 с |
| Питання, вигук, твердження | мітка `question`, `exclamation`, `statement`, потім відповідь відповідної гілки |
| SHA-256 документа в логу | збігається з файлом у Git |
| Suspend і resume | актор `SUSPENDED`, наступна відповідь за 2,2 с |
| Документ із ConfigMap (`systemPromptFrom`, `writer-critics.yaml`) | `Ready` за 11 с; три критики працювали паралельно |
| Langfuse | `invoke_workflow`, `invoke_agent classify`, `invoke_node route`, вузол гілки; по два виклики моделі на хід |
| Зламаний документ (3 варіанти) | `Compatible=True`, `Ready=False`; причина лише в логу worker pod |

**Пастки.**

- Статус Agent каже лише `GoldenActorCrashed`. Причина: `kubectl logs -n kagent deploy/kagent-default | grep -E 'AgentSystem|build workflow'`.
- `converging_routes.yaml` з `anti/` у кластері падає через незареєстровані функції Go, а не через топологію. Топологію показує `broken/converging-llm-routes.yaml`.
- `manifests/harness-and-agent.yaml` не має namespace: і `apply`, і `delete` потребують `-n kagent`.

**Не запускалося:** частина C (`workflowFrom`), `hitl` через UI, `same-output-key.yaml` у кластері.
