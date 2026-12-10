# Day 1 — prerequisites: what to install before the first session

Pins: kagent `v1.0.1` / fork `kagent-dev/substrate v1.0.1` / agentgateway `v1.8.1`; kind `v0.33.0` + node `v1.37.0`. Ukrainian: [PREREQUISITES.uk.md](PREREQUISITES.uk.md). The check script: [`labs/L1.0-tools/check-tools.sh`](labs/L1.0-tools/check-tools.sh).

Do this **before** Day 1. The session starts with the install of the Platform, not with installing tools. Plan 30 to 60 minutes, most of it downloads.

## 1. Your machine

| What | Needed | Why |
|---|---|---|
| Operating system | macOS (arm64 or amd64) or Linux. Windows: WSL2 | kind runs the cluster as a Docker container |
| Memory for Docker | 12 GiB at least, 16 GiB is better | with Langfuse and the OTel Collector the node used about 6.7 GiB (2026-12-07); agentevals and the CI runner are not in yet and will add to it |
| Free disk for Docker | 20 GiB | node image, about 40 container images, three databases |
| Port `8080` on `127.0.0.1` | free | every UI of the Platform is at `http://<name>.localhost:8080` |
| Internet | ghcr.io, quay.io, docker.io, github.com, cr.agentgateway.dev, docker.gitea.com, and the host of your model provider: ollama.com, api.openai.com, api.anthropic.com, generativelanguage.googleapis.com or openrouter.ai | images, charts and two CLI downloads; nothing is pulled from a course server |
| Browser | Chrome, Edge or Firefox. | the browser must open `*.localhost` names; these three resolve them to your machine without any setup |

Docker Desktop: set the memory under **Settings → Resources**. Check with `docker info --format '{{.MemTotal}}'`.

## 2. Tools

Versions are pinned. Never use an installer's `latest` shortcut.

| Tool | Version | Install | Used for |
|---|---|---|---|
| Docker | current Docker Desktop or Engine | [docs.docker.com/get-docker](https://docs.docker.com/get-docker/) | runs the cluster |
| Go | `>= 1.27.5` | [go.dev/dl](https://go.dev/dl/) | the agents of this course are written in Go with ADK; it also installs kind and Task below. 1.27.5 carries the Go security fixes of 2026-12-08 |
| kind | `v0.33.0` | `go install sigs.k8s.io/kind@v0.33.0` | the cluster |
| kubectl | `v1.37.x` | [kubernetes.io/docs/tasks/tools](https://kubernetes.io/docs/tasks/tools/) (choose `v1.37`) | everything |
| git, jq, curl | any recent | your package manager (`brew install jq`, `apt install jq`) | the bootstrap script |
| `kubectl-ate` | `v1.0.1` | `course/platform/bootstrap/install-kubectl-ate.sh` (checks the SHA-256 from the lock file, installs to `~/.local/bin`) | the Agent Substrate CLI: `kubectl ate get actors` |
| kagent CLI | `v1.0.1` exactly | `course/platform/bootstrap/install-kagent-cli.sh` (checks the SHA-256 from the lock file, installs to `~/.local/bin`) | chat and sessions from the terminal (L1.4, L1.5) |
| Task | `v3.54.0` (optional) | `go install github.com/go-task/task/v3/cmd/task@v3.54.0` | short names for the commands, from the repository root: `task tools`, `task install`, `task up`, `task status`, `task agents`, `task chat`; `task --list` shows all |
| helm | any 3.x or 4.x (optional) | [helm.sh](https://helm.sh/docs/intro/install/) | only for the Simple install (L1.2) and for reading charts |

`go install` puts binaries into `$(go env GOPATH)/bin`; that folder and `~/.local/bin` must be on your `PATH`.

An older kagent CLI on your `PATH` is the most common problem: the `0.7.x` CLI cannot talk to this Platform. `check-tools.sh` reports it as `WRONG VERSION`. Put `~/.local/bin` before the folder of the old one, or remove it.

With Task and Go installed, `task install` at the repository root installs kind, Task, `kubectl-ate` and the kagent CLI at the pinned versions, then runs the check. Docker, kubectl, Go, git, jq and curl stay yours to install.

## 3. Accounts and keys

| What | Needed on Day 1 | Note |
|---|---|---|
| One API key of an LLM provider: Ollama Cloud ([ollama.com](https://ollama.com), **Settings → Keys**), OpenAI ([platform.openai.com/api-keys](https://platform.openai.com/api-keys)), Anthropic ([console.anthropic.com/settings/keys](https://console.anthropic.com/settings/keys)), Google AI Studio ([aistudio.google.com/apikey](https://aistudio.google.com/apikey)) or OpenRouter ([openrouter.ai/settings/keys](https://openrouter.ai/settings/keys)) | yes, one is enough | export it as `OLLAMA_API_KEY`, `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GEMINI_API_KEY` or `OPENROUTER_API_KEY` in the shell where you run the bootstrap. It goes into one Kubernetes Secret; never into a file in Git. Ollama Cloud has no free tier (the cheapest plan is $20 a month); the other four bill per use |
| GitHub account | not for the session; yes for the homework | Day 1 reads the Platform repo from a Gitea inside your cluster. You hand in homework as a link to your own GitHub repository, and GitHub is needed again for the Day 4 CI lab |
| Any other account | no | Keycloak, ArgoCD, Gitea and kagent run in your cluster; their passwords are made there |

## 4. Check

```bash
git clone https://github.com/dimetron/agent-platform-course.git
cd agent-platform-course/course/Day1/labs/L1.0-tools
./check-tools.sh
```

Expected: no `MISSING` and no `WRONG VERSION` line, and `port 8080 on 127.0.0.1 is free`. The script installs nothing. Its exit code is `0` only when every required tool is there.

## 5. Optional: download the images ahead

The first install pulls several gigabytes. To spend that time before the session instead of in it, run the install once at home and delete it:

```bash
cd course/platform
export OPENAI_API_KEY=...         # or OLLAMA_API_KEY, ANTHROPIC_API_KEY, GEMINI_API_KEY, OPENROUTER_API_KEY: one is enough
./bootstrap/bootstrap.sh          # or: task up
kubectl --context kind-platform get applications -n argocd -w    # wait until every line is Synced / Healthy
kind delete cluster --name platform                             # the images stay in Docker's cache only partly: see below
```

Deleting the cluster deletes the images that were pulled **inside** the node. What stays cached on your machine is the node image `kindest/node:v1.37.0`, which is the largest single download.

## What you do **not** need to install

ArgoCD, Keycloak, Gitea, CloudNativePG, Agent Substrate, kagent and agentgateway are installed **by the Platform** on Day 1. Do not install any of them by hand.
