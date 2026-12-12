# Експлуатація Platform: drill, ротація CA, відновлення (2026-12-10)

Ризик: **GA release, alpha API (`v1alpha3`)** у kagent: перед кожним оновленням читати diff `go/api/v1alpha3`.

## 1. Зміна версії через lock-файл

Новішого patch для компонентів без бази і не на шляху запитів не було, тому вправа йшла у два кроки: OTel Collector chart `0.184.3 → 0.184.2`, потім `0.184.2 → 0.184.3`. Змінювався один рядок `platform-lock.json`.

| Крок | До нової версії в кластері | Результат |
|---|---|---|
| 0.184.3 → 0.184.2 | 26–29 с | `OutOfSync` → `Synced`, `Healthy` |
| 0.184.2 → 0.184.3 | 26 с | `Synced`, `Healthy`; трейси далі надходять |

Різниця між цими версіями лише в мітках chart (перевірено `helm template` + `diff`), тож вправа доводить механізм, а не поведінку нової версії. Зміни йшли напряму в Gitea, без pull request.

Новіші patch, які чекають окремого рішення: ArgoCD 3.6.6, CloudNativePG 1.30.3, chart Langfuse 2.3.3 (останні два торкаються баз: спершу backup). Версії курсу змінюються лише з датованою пропозицією.

## 2. Ротація CA (план, не виконано)

| Secret | Спливає | Хто використовує |
|---|---|---|
| `service-dns-ca-pool`, `pod-identity-ca-pool`, `postgres-ca-pool` | 2027-12-10 | `podcertificate-controller` |
| `actor-id-ca-pool` | 2027-12-10 | `ate-api-server` |
| `egress-mitm-ca-pool` | 2027-12-10 | `atenet-egress` |
| `actor-id-ca-certs` | 2027-12-10 | `atenet-egress`; Job щоразу будує з `actor-id-ca-pool` |
| `actor-id-jwt-pool` | не сертифікат | `ate-api-server`, `ate-idp-server` |

Нагадування: **2027-10-11** (за 60 днів). Сертифікати баз CNPG спливають раніше, **2027-03-10**; їх має поновити оператор. Перевірити 2027-03-05.

1. Призначити вікно простою. У пулі один CA, а `kubectl ate admin` не має команди додати другий, тож заміна рве довіру одразу.
2. Завершити й призупинити сесії; зробити backup (розділ 3).
3. Зберегти копії шести Secret поза кластером, у зашифрованому вигляді.
4. Видалити шість CA Secret (усі з таблиці, крім `actor-id-jwt-pool`) і синхронізувати `substrate-bootstrap`: Job створює лише відсутні.
5. Перезапустити `podcertificate-controller`, далі `ate-api-server`, `ate-idp-server`, `atenet-egress`, `atenet-router`, atelet, WorkerPool, `kagent-controller`.
6. Перевірити: `ClusterTrustBundle` оновлено, агент відповідає, egress працює, нова дата спливу.

JWT-ключ міняється **без простою**: `add-jwt-key` → зачекати, доки перевіряльники оновлять JWKS → `activate-jwt-key` → зачекати строк життя старих токенів → `remove-jwt-key`.

## 3. Резервні копії: їх немає

Жоден із чотирьох кластерів CNPG не має `backup`, об'єктів `Backup` і `ScheduledBackup` немає. Томи мають політику `Delete`.

| Що зникне разом із кластером | Чи можна відтворити |
|---|---|
| Сесії, задачі, історія kagent (`kagent-pg`) і снапшоти акторів (`rustfs`, `substrate-pg`) | Ні |
| Трейси й оцінки Langfuse (ClickHouse, `langfuse-pg`) | Ні |
| Користувачі Keycloak (`keycloak-pg`) | Realm — з Git; зміни з UI — ні |
| Паролі, CA, ключ Langfuse `encryption-key`, `salt` | Ні: створяться нові, старий backup Langfuse без них не прочитати |
| Конфігурація Platform | Так, з Git. Gitea всередині кластера — не backup |
| Образи `lab-registry` | Так, перезібрати |

Мінімум, щоб це змінити: backup CNPG у S3-сховище **поза** кластером (`rustfs` живе в ньому ж), копія `langfuse-keys` і `langfuse-init`, і хоча б одне пробне відновлення.

## 4. Порядок відновлення (на папері)

1. Клон repo на потрібному коміті; `platform-lock.json` задає всі версії.
2. `kind`, потім `bootstrap.sh` з ключем моделі: ArgoCD і Gitea.
3. **До** першого sync повернути збережені Secret: `langfuse-keys`, CA pools, `actor-id-jwt-pool`. Job їх не перезапише.
4. Оператори й CRD; кластери CNPG з `bootstrap.recovery` замість `initdb`.
5. Вміст `rustfs`, разом із `substrate-pg`: база без снапшотів (і навпаки) непридатна.
6. Решта waves: Substrate, Keycloak, kagent, gateway, Langfuse, collector.
7. Перевірка: усі Applications `Synced/Healthy`; в агентів `desiredRevision == latestSuccessfulRevision`; одна сесія відповідає; у Langfuse з'явився **новий трейс агента** (здоровий ArgoCD цього не гарантує, див. L4.3).

Git не скасовує міграції баз: після невдалого оновлення компонента з базою потрібен backup, а не revert.
