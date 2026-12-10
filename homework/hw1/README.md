# ДЗ 1 — власна Platform і перший агент

Локальне встановлення (Local deploy) на Ubuntu 24.04, кластер kind `platform`. Провайдер моделі: Anthropic, `claude-haiku-5-5`, через agentgateway.

## 1. Platform встановлено

Усі 27 Applications мають стан `Synced` і `Healthy`: 26 з курсу і мій `agents`.

- Інструменти: [evidence/check-tools.txt](evidence/check-tools.txt)
- Applications: [evidence/applications.txt](evidence/applications.txt)

ArgoCD після входу через Keycloak (ліворуч лічильники: Healthy 27, Synced 27):

![ArgoCD](screenshots/argocd.png)

UI kagent після SSO, користувач `learner`:

![kagent UI](screenshots/kagent-ui.png)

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

У trace видно весь шлях: A2A-запит → `invoke_agent hello` → `generate_content claude-haiku-5-5` → gateway → `api.anthropic.com`.

![Trace у Langfuse](screenshots/langfuse-trace.png)

## 4. Suspend і resume (L1.5)

Заміри: [evidence/suspend-resume.txt](evidence/suspend-resume.txt), стан Actor після ходу: [evidence/actors.txt](evidence/actors.txt)

1. Після відповіді Actor за 1–2 секунди переходить у `SUSPENDED` і звільняє worker pod, а Session лишається `READY`.
2. Resume тривав близько 4 с після довгого сну і близько 1 с після хвилинної паузи.
3. Переживає: історія розмови (агент пам'ятає «pelican»). Не переживає: пам'ять процесу (за документацією, окремо не перевірено).

## 5. Що я зберігав би в DurableDir, а що тримав би в пам'яті

Правило: якщо втрата даних між двома повідомленнями зламає роботу агента, їм не місце лише в пам'яті. Після кожної відповіді kagent присипляє Actor зі snapshot `VOLUMES`: файли в DurableDir (`/data`) лишаються, а процес стартує заново.

| Де | Що | Чому |
|---|---|---|
| DurableDir | робочі файли задачі: клонований репозиторій, чернетки, проміжні результати | їх довго або дорого створювати знову |
| DurableDir | прогрес багатокрокової задачі, локальна SQLite-база | агент продовжує з того самого кроку |
| Пам'ять | відкриті з'єднання, HTTP-клієнти, дочірні процеси | snapshot їх не зберігає, тож після resume їх треба створити знову |
| Пам'ять | кеші та розібрана конфігурація | їх легко відновити, втрата лише трохи сповільнить відповідь |

Не зберігав би в жодному з них:

- **Ключі провайдерів:** вони лишаються в gateway, бо файл із DurableDir потрапив би у snapshot в S3.
- **Дані, потрібні кільком сесіям:** DurableDir належить одному Actor, тому для них краще зовнішня база.
