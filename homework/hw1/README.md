# ДЗ 1 — власна Platform і перший агент

Локальне встановлення (Local deploy) на Ubuntu 24.04, кластер kind `platform`. Провайдер моделі: Anthropic, `claude-haiku-5-5`, через agentgateway.

## 1. Platform встановлено

Усі 27 Applications мають стан `Synced` і `Healthy`: 26 з курсу і мій `agents`.

- Інструменти: [evidence/check-tools.txt](evidence/check-tools.txt)
- Applications: [evidence/applications.txt](evidence/applications.txt)

<!-- TODO: screenshots/argocd.png — http://argocd.localhost:8080, усі Applications Synced / Healthy -->
<!-- TODO: screenshots/kagent-ui.png — http://kagent.localhost:8080 після входу через Keycloak SSO -->

**Проблема під час встановлення.** `langfuse-web` падав у `CrashLoopBackOff` з помилкою Prisma `P3009`: liveness probe зупинила под посеред першої міграції PostgreSQL. База була порожня, а перервана міграція нічого не змінила, тому її позначено відкоченою (`prisma migrate resolve --rolled-back`), а всі міграції виконано в одноразовому Job без проб.

## 2. Агент `hello` у Platform repo

- Маніфест: [course/platform/components/agents/hello.yaml](../../course/platform/components/agents/hello.yaml)
- Application `agents`, wave 8: [course/platform/apps/templates/wave8-agents.yaml](../../course/platform/apps/templates/wave8-agents.yaml)
- Об'єкти в кластері: [evidence/kagent-objects.txt](evidence/kagent-objects.txt)

Спершу агента створено через `kubectl apply`, потім його під керування взяв ArgoCD.

## 3. Чат, gateway і trace

- Перша розмова: [evidence/chat-first.txt](evidence/chat-first.txt)
- Та сама сесія після передачі агента ArgoCD: [evidence/chat-after-argocd-sync.txt](evidence/chat-after-argocd-sync.txt)
- Виклик моделі пройшов через gateway, `http.status=200`: [evidence/gateway-log.txt](evidence/gateway-log.txt)
- Session `01a25f9d-6e54-7854-8372-18afe06ef4e6`, trace у Langfuse `c98657b6c3e2f57b9766855c0bdb88e7`

<!-- TODO: screenshots/langfuse-trace.png — цей trace у http://langfuse.localhost:8080 -->

## 4. Suspend і resume (L1.5)

Заміри: [evidence/suspend-resume.txt](evidence/suspend-resume.txt), стан Actor після ходу: [evidence/actors.txt](evidence/actors.txt)

<!-- TODO: чернетка, перекажіть своїми словами -->
1. Після відповіді Actor за 1–2 секунди переходить у `SUSPENDED` і звільняє worker pod, а Session лишається `READY`.
2. Resume тривав близько 4 с після довгого сну і близько 1 с після хвилинної паузи.
3. Переживає: історія розмови (агент пам'ятає «pelican»). Не переживає: пам'ять процесу (за документацією, окремо не перевірено).

## 5. Що я зберігав би в DurableDir, а що тримав би в пам'яті

<!-- TODO: ваша відповідь -->
