# Enterprise Agent Platform on Kubernetes and Agent Substrate — course materials

Learner materials for the FWDays Academy crash course **«AI-агенти на ADK 2.x у Kubernetes»** (10–19 December 2026). Mentor: Dmytro Rashko.

Pins: kagent `v1.0.1`, fork `kagent-dev/substrate v1.0.1`, agentgateway `v1.8.1`, kind `v0.33.0` with node `v1.37.0`, ADK Go `v2.9.1` with Go `1.27.5`. Every version is in [`course/platform/platform-lock.json`](course/platform/platform-lock.json).

## Start here

1. Install the tools: [`course/Day1/PREREQUISITES.md`](course/Day1/PREREQUISITES.md) · [українською](course/Day1/PREREQUISITES.uk.md)
2. Check them: `course/Day1/labs/L1.0-tools/check-tools.sh` (or `task tools`)
3. The Platform you install on Day 1: [`course/platform/`](course/platform/README.md)
4. The four Days: [`course/README.md`](course/README.md) · [українською](course/README.uk.md)

## Task: short names for the commands

[Task](https://taskfile.dev) runs the course commands from the root of this repository. It is optional: each task runs one script or one `kubectl` or `kagent` command that you can also run by hand. `task --list` shows them all.

```bash
go install github.com/go-task/task/v3/cmd/task@v3.54.0
task tools                        # check the prerequisites (installs nothing)
task install                      # install the pinned kind, Task, kubectl-ate and kagent CLI into ~/.local/bin and $(go env GOPATH)/bin
export OLLAMA_API_KEY=...         # or OPENAI_API_KEY, ANTHROPIC_API_KEY, GEMINI_API_KEY, OPENROUTER_API_KEY: one is enough
task up                           # create the kind cluster and install the Platform
task status                       # every Application Synced and Healthy? (task watch follows them)
task urls password                # the UI addresses and the learner's password
```

The kagent CLI talks to the kagent controller in the cluster; each task opens a port-forward for the length of one command.

| Task | What it does |
|---|---|
| `task agents` · `task agent AGENT=hello` | list the Agents, show one |
| `task templates` | list the AgentTemplates |
| `task apply FILE=agent.yaml` | create or update an Agent or AgentTemplate |
| `task chat AGENT=hello TASK="Hi"` | start a Session and stream the answer; it prints the Session id |
| `task chat SESSION=<id> TASK="..."` | continue that conversation |
| `task sessions` · `task session SESSION=<id>` · `task session-delete SESSION=<id>` | your Sessions |
| `task actors` | the Agent Substrate Actors behind the Sessions (`kubectl ate`) |
| `task kagent -- <args>` | any other kagent CLI command, e.g. `task kagent -- agent session list` |
| `task kagent-version` | CLI and server version: both must be `1.0.1` |
| `task ui` | open the kagent UI |
| `task down` | delete the cluster and all its data (asks first) |

A cluster with another name: `CLUSTER=<name> task <task>` (the default is `platform`).

## Homework

Make your own repository from this one, do the work there, and add the mentor (`dimetron`) as a collaborator. Put each homework in `homework/hwN/` with a `README.md` and the evidence the task names. Never commit keys or passwords; `.env` is ignored by Git. Deadline: 25 December 2026.

## Skills for your coding agent

`.claude/skills/` holds one skill per Platform component: how it is installed here, how to change its configuration, what bites, and how to verify it. Claude Code loads them by itself when you open this repository; any other agent can read the `SKILL.md` files. Start with `argocd-platform`: it has the table of ArgoCD Applications and the skill for each (`platform-foundations`, `substrate-platform`, `kagent-platform`, `agentgateway-platform`, `keycloak-sso`, `cnpg-postgres`, `langfuse-selfhost`, `otel-collector`, `kubectl-ate`). The skills are written for the mentor's working repository, so they also name `AGENTS.md` and other skills that are not published here.

## Names of records that are not published here

These materials are a copy of the `course/` folder of the mentor's working repository. They are written as plain text, not links, because the files are not published here.

# Матеріали курсу

Навчальні матеріали Crash Course **«AI-агенти на ADK 2.x у Kubernetes»** від FWDays Academy (10–19 грудня 2026). Ментор: Дмитро Рашко.

Pins: kagent `v1.0.1`, fork `kagent-dev/substrate v1.0.1`, agentgateway `v1.8.1`, kind `v0.33.0` з вузлом `v1.37.0`, ADK Go `v2.9.1` з Go `1.27.5`. Усі версії — у [`course/platform/platform-lock.json`](course/platform/platform-lock.json).

## З чого почати

1. Встановіть інструменти: [`course/Day1/PREREQUISITES.uk.md`](course/Day1/PREREQUISITES.uk.md)
2. Перевірте їх: `course/Day1/labs/L1.0-tools/check-tools.sh` (або `task tools`)
3. Platform, яку ви встановлюєте в День 1: [`course/platform/`](course/platform/README.uk.md)
4. Чотири дні: [`course/README.uk.md`](course/README.uk.md)

## Task: короткі назви команд

[Task](https://taskfile.dev) запускає команди курсу з кореня цього репозиторію. Він необов'язковий: кожен task виконує один скрипт або одну команду `kubectl` чи `kagent`, яку можна запустити й вручну. `task --list` показує всі.

```bash
go install github.com/go-task/task/v3/cmd/task@v3.54.0
task tools                        # перевірити інструменти (нічого не встановлює)
task install                      # встановити закріплені kind, Task, kubectl-ate і kagent CLI у ~/.local/bin та $(go env GOPATH)/bin
export OLLAMA_API_KEY=...         # або OPENAI_API_KEY, ANTHROPIC_API_KEY, GEMINI_API_KEY, OPENROUTER_API_KEY: достатньо одного
task up                           # створити kind-кластер і встановити Platform
task status                       # усі Applications Synced і Healthy? (task watch стежить за ними)
task urls password                # адреси UI і пароль learner
```

kagent CLI звертається до контролера kagent у кластері; кожен task відкриває port-forward на час однієї команди.

| Task | Що робить |
|---|---|
| `task agents` · `task agent AGENT=hello` | список Agents, один Agent |
| `task templates` | список AgentTemplates |
| `task apply FILE=agent.yaml` | створити або оновити Agent чи AgentTemplate |
| `task chat AGENT=hello TASK="Привіт"` | почати Session і отримати відповідь потоком; друкує id Session |
| `task chat SESSION=<id> TASK="..."` | продовжити цю розмову |
| `task sessions` · `task session SESSION=<id>` · `task session-delete SESSION=<id>` | ваші Sessions |
| `task actors` | Actors в Agent Substrate за цими Sessions (`kubectl ate`) |
| `task kagent -- <args>` | будь-яка інша команда kagent CLI, напр. `task kagent -- agent session list` |
| `task kagent-version` | версія CLI і сервера: обидві мають бути `1.0.1` |
| `task ui` | відкрити kagent UI |
| `task down` | видалити кластер з усіма даними (спершу перепитує) |

Кластер з іншою назвою: `CLUSTER=<name> task <task>` (типово `platform`).

## Домашні завдання

Зробіть власний репозиторій із цього, працюйте в ньому і додайте ментора (`dimetron`) у collaborators. Кожне завдання — у теці `homework/hwN/` з файлом `README.md` і доказами, названими в завданні. Не комітьте ключі та паролі; `.env` Git ігнорує. Дедлайн: 25 грудня 2026.

## Skills для вашого coding-агента

У теці `.claude/skills/` — по одному skill на кожен компонент Platform: як його встановлено тут, як змінити конфігурацію, на чому можна спіткнутися і як перевірити. Claude Code підхоплює їх сам, коли ви відкриваєте цей репозиторій; будь-який інший агент може прочитати файли `SKILL.md`. Почніть з `argocd-platform`: там таблиця ArgoCD Applications і skill для кожної (`platform-foundations`, `substrate-platform`, `kagent-platform`, `agentgateway-platform`, `keycloak-sso`, `cnpg-postgres`, `langfuse-selfhost`, `otel-collector`, `kubectl-ate`). Skills написані для робочого репозиторію ментора, тому згадують також `AGENTS.md` та інші skills, яких тут немає.

## Назви записів, яких тут немає

Ці матеріали — копія теки `course/` з робочого репозиторію ментора. Вони подані звичайним текстом, а не посиланнями, бо цих файлів тут немає.
