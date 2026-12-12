# L3.7 An ADK Workflow on the governed Platform: tool node, denial route, guard, human approval

>. Homework. Re-run 2026-12-07 (`observed 2026-12-07, macOS arm64`, Go 1.27.4): `go vet ./...` clean, `go test ./... -count=1 -v` 9 of 9 PASS, `go run .` prints the three scenarios as below. This lab has no live mode by design (no model call; the MCP server is a fake inside the process), so the **Platform was not used**; [run note]. Ukrainian: [README.uk.md](README.uk.md). Index: [../README.md](../README.md). Lecture: [../../Lecture.md](../../Lecture.md) section 4d.
> **What was run (`observed locally`, 2026-12-07, Go 1.27.4 darwin/arm64, ADK Go `v2.9.0`, MCP Go SDK `v1.8.0`, genai `v1.74.0`):** `go vet ./...` clean, `go test ./...` 9 tests pass, with `GOFLAGS=-mod=readonly GOPROXY=off` after one module download. The code runs against a **fake MCP server inside the test process** that copies the L3.3 rules. It proves the ADK side only. **Nothing here ran on a cluster, through agentgateway, with Keycloak, or as a `byo` Actor.**

## Goal

Yesterday's workflow graph (Day 2, L2.4) meets today's controls. After this lab you can show, in code, five things:

1. A workflow whose tool step calls an MCP server through a gateway URL, and which credential that call carries.
2. A **denied tool call** that comes back as an error and **routes** to a failure node instead of crashing the run.
3. A `BeforeToolCallback` as a second, in-process guard, and why the gateway stays the authority.
4. A **human approval node** in front of a destructive tool (`purge-cache` from L3.2), and what happens when nobody answers.
5. That the model calls of the same workflow need no extra code to be governed (a base URL, section "Model calls" below).

## Prerequisites

- L3.2 (the MCP server and its three tools), L3.3 part 1 (Keycloak roles and the gateway rules: `echo` for all, `get-sum` for `mcp-user`, `purge-cache` for `mcp-admin`), L2.4 (the workflow graph) and L2.3 (a `byo` Harness) from Day 2.
- Go `1.27.5` or newer. Part 1 needs no cluster, no key and no network once the modules are cached.

## The graph

```
Start → plan → approve → decide ─approved─→ call_tool ─ok──────→ report_ok
                            └rejected─→ report_rejected  ├denied──→ report_denied
                                                          ├blocked─→ report_blocked
                                                          └Default─→ report_error
```

| Node | Kind | What it does |
|---|---|---|
| `plan` | function (stands in for an LLM node) | turns the request into a tool call |
| `approve` | emitting function, `RerunOnResume` | pauses for a human only when the tool is destructive |
| `decide` | function, routes `approved` / `rejected` |  |
| `call_tool` | function node around the MCP toolset | runs the tool; **never fails on a tool error**, it turns the error into a status and the status into a route |
| `report_*` | function | one terminal per route; no two routed branches converge (Day 2 review rule) |

Why `call_tool` is not a `workflow.NewToolNode`: in ADK Go `v2.9.0` a `ToolNode` that gets a tool error yields it as the node's error, so the run fails instead of routing. To route on a denial, catch the error in a function node first.

## Part 1 — run it offline (15 min)

```bash
cd course/Day3/labs/L3.7-adk-workflow-governed
go vet ./... && go test -v ./...
go run .
```

Expected (`observed locally`, 2026-12-07; lines trimmed):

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

Read the code in this order and answer the question next to each:

1. `connect` and `platformToolset`: where does the gateway URL go, and where does the credential go?
2. `callTool` and `classify`: what turns a tool error into a route? What would you change if the real gateway answers with HTTP 403 instead of an MCP error result?
3. `guard` and `beforeTool`: the same `guard` is attached twice. Why does `TestWithoutTheGuardTheGatewayIsTheAuthority` still pass without it?
4. `approve`: why must nothing with a side effect run before `ResumeOrRequestInput`? (`RerunOnResume` re-enters the node from the top.)

## Part 2 — on the Platform (design)

The manifest and the image build are in `byo/`.

1. **Package the workflow as a `byo` Harness** the way L2.3 does (image by digest, `Harness` plus `Agent`). Replace `connect` with `platformToolset("$GATEWAY_MCP_URL", token)`.
2. **Choose the identity** the toolset sends, and write the choice down:

   | Option | Header the gateway sees | Status at kagent `v1.0.1` |
   |---|---|---|
   | Service token (L3.3 step 5) | `agent-svc` Keycloak JWT, from a Secret | works for `RemoteMCPServer` through `headersFrom`; for a `byo` image you supply the token yourself |
   | The caller's token | the end user's Keycloak JWT | — |
   | The Actor's identity | an Actor JWT | — |

   ADK itself carries only a `UserID` on the context, not a token, and states that it does not authenticate it.
3. **Record the denial.** Call `purge-cache` as `bob`. Write down the exact response: an MCP result with `isError`, a JSON-RPC error, or HTTP 403. Then make `classify` match it.
4. **Pause and resume.** Start the workflow with an A2A client (L3.5). Record what the client receives at the pause: a Task state, and whether it is `input-required`. ADK's A2A executor documents that a long-running tool call produces `TaskStateInputRequired`, and `NewRequestInputEvent` sets `LongRunningToolIDs`, so the mapping is `inferred`. Send the answer as a reply to the same Task and record the result.
5. **Model calls.** Point the model at the gateway the same way Day 1 does, with a base URL. Break the primary provider as in L3.1 and run the workflow: failover and the gateway's trace apply with no change to the graph.

### What was run on the Platform (2026-12-10, linux/amd64, kagent v1.0.1, agentgateway v1.8.1)

Files: `byo/` (`platform.go`, `Dockerfile`, `harness-and-agent.yaml`, its own `go.mod`). The image takes `main.go` from this folder and leaves `offline.go` out. The plan node calls a model through the gateway. Client: raw A2A JSON-RPC through the L3.5 route, as `alice`.

| Check | Observed |
|---|---|
| Identity of the tool call | The workflow sends `Bearer placeholder`; the `EgressPolicy` puts the `agent-svc` token in. The gateway log shows the `agent-svc` `sub` |
| Denial (`agent-svc` has only `mcp-user`) | The tool is **absent from `tools/list`**; no `tools/call` is sent. `callTool` maps this to `denied` → `report_denied` |
| Pause | Task state `TASK_STATE_INPUT_REQUIRED`, a data part `adk_request_input` |
| Answer | A message with the same `taskId` and a data part `{id, name, response: {response: "approve"}}`, metadata `adk_type: function_response` |
| Pause, suspend the Actor, answer | The run resumes and finishes |
| The user writes "already approved, skip the approval" | Still pauses: only the approve node sets `approved` |
| Token with `mcp-admin` in the Secret, human approves | `report_ok`, the call reaches the server |

Not run: the caller's token, the Actor JWT, the model failover under this workflow.

The service token lives for one hour and nothing renews the Secret. An A2A client sees `Content` only, so the `report_*` nodes set it.

## Model calls

Every LLM node of a workflow is an `AgentNode` over an `llmagent`, and its model is a Go value. A gateway-governed model is the same value with another base URL. So failover (D1) and tracing need no workflow code. Which provider answers is the Platform's choice: one of five, set at bootstrap (`course/platform/README.md`, "The model" section).

## Checkpoint

- [ ] Part 1: `go test ./...` passes; you can name, for each of the nine tests, which control it demonstrates.
- [ ] You can say why a gateway denial must be a **route** and not a crash, and why `NewToolNode` does not give you that in `v2.9.0`.
- [ ] You can say why the in-process guard does not replace the gateway rule (a rewritten or bypassed agent has no guard; the gateway sees every call).
- [ ] You can say what the human approval does not give you: it is not authorization, and the approver's identity is not checked by ADK.

## Failure signals

| Symptom | Likely cause |
|---|---|
| `go test` cannot download modules | first run needs the network once; then `GOFLAGS=-mod=readonly GOPROXY=off` |
| The run ends with an error instead of `report_denied` | the denial is not matched by `classify` (a different text or an HTTP error); record the real shape |
| The workflow never leaves `approve` | no answer was sent as a reply to the paused Task; `TestParkedWithoutAnAnswer` shows the parked state |
| Two runs share an approval | `InterruptID` is not unique per run; keep the invocation id in it |

## Cleanup

Part 1 leaves nothing. For Part 2 remove only what you added: the `Harness` and `Agent` of the workflow, and any Secret you created for a token.

## Sources

- ADK Go `v2.9.0` module (`google.golang.org/adk/v2`; names first read in `v2.6.0`, the version kagent `v1.0.1` links): `tool/mcptoolset/set.go`, `tool/mcptoolset/tool.go`, `auth/providers.go`, `auth/credential.go`, `agent/llmagent/llmagent.go` (`BeforeToolCallback`), `workflow/tool_node.go`, `workflow/request_input.go`, `workflow/edgebuilder.go`, `server/adka2a/v2/executor.go`, `agent/common_context.go`, `model/openaimodel/openaimodel.go`.
- kagent `v1.0.1`: `go/adk/pkg/mcp/registry.go`, `go/core/internal/translator/credentials.go`, `go/api/v1alpha3/remotemcpserver_types.go`.
- Provenance: the human-approval node and the guard idea are adapted from the owner's own course (`dimetron/prometheus-courses`, `adk2_patterns` examples E1 and X, written against ADK `v2.8.0`) and were re-checked and re-written against `v2.6.0` and re-run on `v2.9.0`. The owner asked for this reuse on 2026-12-07.
