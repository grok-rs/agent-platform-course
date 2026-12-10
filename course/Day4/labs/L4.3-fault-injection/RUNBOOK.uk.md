# Runbook: збої, внесені 2026-12-10 (kagent v1.0.1, agentgateway v1.8.1, kind)

Файли: `gateway-faults.k8s.yaml`, `chaos-agents.k8s.yaml`. «Час» — від дії до першого сигналу.

| # | Збій | Перший сигнал | Де дивитися | Час | Виправлення |
|---|---|---|---|---|---|
| 1a | Модель 503 | Task `FAILED`, `OpenAI API error: 503`; у трейсі 3 спроби | `kagent agent invoke`; span `HTTP POST`, `error.type=503` | 2,6 с | Провайдер або failover (L3.1) |
| 1b | Модель 429 | Те саме, `429`, 3 спроби | `error.type=429` | 2,4 с | Чекати, підняти ліміт, інший провайдер |
| 1c | 401 від самого gateway | `401`, одна спроба, `reason=DirectResponse` | Лог gateway | 1 с | Політика маршруту |
| 1d | Затримка 5 с | Відповідь є, але за 6,5 с | Тривалість span моделі | 6,5 с | Провайдер, timeout |
| 2 | Немає Secret з ключем | `ResolvedRefs=False`; на ModelConfig `APIKeySecretNotFound` | `kubectl describe modelconfig` | < 5 с | Створити Secret |
| 3 | Хибний ключ провайдера | `401`, але у трейсі **є** span `POST api.anthropic.com` з 401 | Трейс або лог gateway | 1 с | Ключ у Secret шлюзу |
| 4 | Egress заборонено | `Name or service not known` (DNS, не 403) | Запуск команди в sandbox (L3.4) | одразу | `EgressPolicy` і посилання на неї |
| 5 | Хибний digest | `Preparing`, потім `ActorTemplateRetrying` з `could not pull image …` | `kubectl describe sandboxtemplate` | до 2 хв | Правильний digest |
| 6 | Worker убито посеред відповіді | `upstream connection failed`; актор `CRASHED` | `kubectl ate get actor` | 1 с | `SessionService.RevertSession` |
| 7 | Невдалий sync ArgoCD | `Unknown`, `ComparisonError: app path does not exist`; health лишається `Healthy` | `kubectl get application -n argocd` | < 15 с | Шлях у Git |
| 8 | Job без runner | `queued`, runners: 0 | `gh run list` | одразу | `runner/run-once.sh` (L4.2), job пройшла за 27 с |
| 9 | Egress wildcard, metadata | Admission відхиляє `*`, `https://*` і IP-адреси; `https://*.example.com` дозволено | `kubectl apply --dry-run=server` | одразу | Точні імена |

## Пастки

- **Помилка моделі не червона на span моделі.** `generate_content` має рівень `DEFAULT` і лише `finish_reasons=["error"]`. Фільтрувати треба `error.type` на `HTTP POST`.
- **401 від gateway і 401 від провайдера однакові для клієнта.** Різниця у трейсі: чи є вихідний span до провайдера.
- **Після падіння Worker kagent показує сесію `READY`**, а нові повідомлення отримують `resource conflict`. Правду каже лише `kubectl ate get actor`. Саме воно не відновлюється, а в CLI немає команди revert: потрібен виклик API. Обірвана відповідь не повторюється.
- **Від убитого виклику трейсу агента немає**, тож цей збій за Langfuse не видно.
- **Здоровий ArgoCD не означає правильну конфігурацію.** Дубльований ключ `config:` у values тихо вимкнув телеметрію kagent, а застосунок лишався `Synced/Healthy` (L4.1).
