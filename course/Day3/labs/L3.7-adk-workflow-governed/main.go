// Offline sketch: a fake MCP server stands in for the L3.2 server behind
// agentgateway, and a scripted model stands in for the LLM. What is real is
// the ADK side: mcptoolset, workflow nodes and routes, BeforeToolCallbacks and
// the human-input pause (ResumeOrRequestInput).
//
//	Start → plan → approve → decide ─approved─→ call_tool ─ok──────→ report_ok
//	                                └rejected─→ report_rejected
//
//	approve pauses for a human only when the tool is destructive. No two routed
//	branches converge on one node (the course's review rule, Day 2 section 8).
//	call_tool then routes on its own result:
//	call_tool ─ok──────→ report_ok
//	          ├denied──→ report_denied   (the failure route)
//	          └Default─→ report_error
//
//	go run .      # prints three scripted runs
//	go test ./... # the same runs as assertions
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"slices"
	"strings"
	"sync"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/agent/workflowagent"
	"google.golang.org/adk/v2/auth"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/mcptoolset"
	"google.golang.org/adk/v2/workflow"
	"google.golang.org/genai"
)

// ---------------------------------------------------------------------------
// The stand-in for L3.2 behind agentgateway. The rules copy L3.3: echo for
// everyone, get-sum for mcp-user, purge-cache for mcp-admin. The real denial
// with isError=true, which is one of the shapes the lab must record.
// ---------------------------------------------------------------------------

var toolRoles = map[string]string{"echo": "", "get-sum": "mcp-user", "purge-cache": "mcp-admin"}

// fakeGateway holds the caller's roles (the JWT claim) and counts server hits.
type fakeGateway struct {
	mu    sync.Mutex
	Roles []string
	Hits  map[string]int
}

func (g *fakeGateway) allowed(toolName string) bool {
	need := toolRoles[toolName]
	return need == "" || slices.Contains(g.Roles, need)
}

func (g *fakeGateway) hit(toolName string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Hits[toolName]++
}

func (g *fakeGateway) Count(toolName string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.Hits[toolName]
}

type toolOut struct {
	Result string `json:"result"`
}

func deny(name string) (*mcp.CallToolResult, toolOut, error) {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: fmt.Sprintf("tool %q denied for this caller", name)}},
	}, toolOut{}, nil
}

// connect starts the fake server in-process and returns an ADK toolset on it.
func connect(ctx context.Context, g *fakeGateway) (tool.Toolset, error) {
	srv := mcp.NewServer(&mcp.Implementation{Name: "course-tools", Version: "0.0.1"}, nil)

	type echoIn struct {
		Text string `json:"text"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "echo", Description: "Echo text."},
		func(_ context.Context, _ *mcp.CallToolRequest, in echoIn) (*mcp.CallToolResult, toolOut, error) {
			if !g.allowed("echo") {
				return deny("echo")
			}
			g.hit("echo")
			return nil, toolOut{Result: in.Text}, nil
		})

	type sumIn struct {
		A float64 `json:"a"`
		B float64 `json:"b"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "get-sum", Description: "Add two numbers."},
		func(_ context.Context, _ *mcp.CallToolRequest, in sumIn) (*mcp.CallToolResult, toolOut, error) {
			if !g.allowed("get-sum") {
				return deny("get-sum")
			}
			g.hit("get-sum")
			return nil, toolOut{Result: fmt.Sprint(in.A + in.B)}, nil
		})

	type purgeIn struct {
		Cache string `json:"cache"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "purge-cache", Description: "Purge a cache. Destructive."},
		func(_ context.Context, _ *mcp.CallToolRequest, in purgeIn) (*mcp.CallToolResult, toolOut, error) {
			if !g.allowed("purge-cache") {
				return deny("purge-cache")
			}
			g.hit("purge-cache")
			return nil, toolOut{Result: "purged " + in.Cache}, nil
		})

	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverSide, nil); err != nil {
		return nil, err
	}
	// On the Platform this is Config{Endpoint: "<gateway URL>/mcp", Auth: ...}.
	return mcptoolset.New(mcptoolset.Config{Transport: clientSide})
}

// platformToolset is the line that changes on the Platform: the same toolset,
// pointed at the gateway URL, with a credential provider that puts a bearer
// token on every request. Which token the provider returns (the caller's
// Keycloak JWT, a service token, an Actor JWT) is the open question of lecture
// section 4d; here it is a function you pass in.
func platformToolset(endpoint string, token func(context.Context) (string, error)) (tool.Toolset, error) {
	return mcptoolset.New(mcptoolset.Config{
		Endpoint: endpoint,
		Auth: auth.ProviderFunc(func(ctx context.Context) (auth.Credential, error) {
			tok, err := token(ctx)
			if err != nil {
				return nil, err
			}
			return auth.BearerCredential{Token: tok}, nil
		}),
	})
}

// ---------------------------------------------------------------------------
// The in-process guard: the same function is attached twice, as a BeforeTool
// callback on an LLM agent and as a check in the workflow's call_tool node.
// It is a second guard. The gateway rules stay the authority.
// ---------------------------------------------------------------------------

var destructive = map[string]bool{"purge-cache": true}

var errBlocked = errors.New("blocked by the in-process guard")

// guard refuses a destructive tool that no human approved, and any tool that
// is not on the allowlist.
func guard(name string, approved bool) error {
	if _, ok := toolRoles[name]; !ok {
		return fmt.Errorf("%w: %q is not on the allowlist", errBlocked, name)
	}
	if destructive[name] && !approved {
		return fmt.Errorf("%w: %q needs a human approval", errBlocked, name)
	}
	return nil
}

func beforeTool(_ agent.Context, t tool.Tool, _ map[string]any) (map[string]any, error) {
	if err := guard(t.Name(), false); err != nil {
		// A non-nil result skips the tool call and becomes the tool result.
		return map[string]any{"error": err.Error()}, nil
	}
	return nil, nil
}

// ---------------------------------------------------------------------------
// The workflow.
// ---------------------------------------------------------------------------

type toolCall struct {
	Tool     string         `json:"tool"`
	Args     map[string]any `json:"args"`
	Approved bool           `json:"approved"`
}

type callResult struct {
	Tool   string `json:"tool"`
	Status string `json:"status"` // ok | denied | blocked | error
	Detail string `json:"detail"`
}

// plan stands in for an LLM node that turns a request into a tool call.
func plan(_ agent.Context, in string) (toolCall, error) {
	low := strings.ToLower(in)
	switch {
	case strings.Contains(low, "purge"):
		return toolCall{Tool: "purge-cache", Args: map[string]any{"cache": "edge"}}, nil
	case strings.Contains(low, "add"):
		return toolCall{Tool: "get-sum", Args: map[string]any{"a": 2, "b": 3}}, nil
	default:
		return toolCall{Tool: "echo", Args: map[string]any{"text": in}}, nil
	}
}

func route(ctx agent.Context, out any, routes ...string) *session.Event {
	ev := session.NewEvent(ctx, ctx.InvocationID())
	ev.Output = out
	ev.Routes = routes
	return ev
}

// approve pauses the workflow for a human when the tool is destructive and lets
// every other tool through. RerunOnResume re-enters this node
// from the top after the answer, so nothing with a side effect runs before the
// pause. On the A2A wire the pause is a task in the input-required state.
func approve(ctx agent.Context, in toolCall, emit func(*session.Event) error) (toolCall, error) {
	if !destructive[in.Tool] {
		in.Approved = true
		return in, nil
	}
	reply, err := workflow.ResumeOrRequestInput(ctx, emit, session.RequestInput{
		InterruptID: "approve-" + ctx.InvocationID(),
		Message:     fmt.Sprintf("Approve %s(%v)? (approve/reject)", in.Tool, in.Args),
		Payload:     in,
	})
	if err != nil {
		return toolCall{}, err
	}
	s, _ := reply.(string)
	in.Approved = strings.EqualFold(strings.TrimSpace(s), "approve")
	return in, nil
}

func decide(ctx agent.Context, in toolCall) (*session.Event, error) {
	if in.Approved {
		return route(ctx, in, "approved"), nil
	}
	return route(ctx, in, "rejected"), nil
}

// classify turns a tool error into a status the graph can route on. The
func classify(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, errBlocked):
		return "blocked"
	// agentgateway v1.8.1 answers a direct call to a hidden tool with -32602 "unknown resource" (seen in L3.3).
	case strings.Contains(err.Error(), "denied"), strings.Contains(err.Error(), "unknown resource"):
		return "denied"
	default:
		return "error"
	}
}

// callTool runs one MCP tool through the toolset and never fails the node on a
// tool error: the error becomes a status, and the status becomes a route.
func callTool(ts tool.Toolset) func(agent.Context, toolCall) (*session.Event, error) {
	return func(ctx agent.Context, in toolCall) (*session.Event, error) {
		res := callResult{Tool: in.Tool}
		if err := guard(in.Tool, in.Approved); err != nil {
			res.Status, res.Detail = "blocked", err.Error()
			return route(ctx, res, res.Status), nil
		}
		tools, err := ts.Tools(ctx)
		if err != nil {
			return nil, err
		}
		i := slices.IndexFunc(tools, func(t tool.Tool) bool { return t.Name() == in.Tool })
		if i < 0 {
			// The guard let the name through, so the tool is a known one: the gateway hides tools the caller's role may not call.
			res.Status, res.Detail = "denied", "tool not listed for this caller"
			return route(ctx, res, res.Status), nil
		}
		runner, ok := tools[i].(interface {
			Run(agent.Context, any) (map[string]any, error)
		})
		if !ok {
			return nil, fmt.Errorf("tool %q is not runnable", in.Tool)
		}
		tctx := agent.NewToolContext(ctx, "call-"+in.Tool, &session.EventActions{}, nil)
		out, err := runner.Run(tctx, in.Args)
		res.Status = classify(err)
		if err != nil {
			res.Detail = err.Error()
		} else {
			res.Detail = fmt.Sprint(out)
		}
		return route(ctx, res, res.Status), nil
	}
}

// final ends a branch. The text goes into Content too: an A2A client gets Content only, never a node's Output.
func final(ctx agent.Context, text string) *session.Event {
	ev := route(ctx, text)
	ev.Content = genai.NewContentFromText(text, genai.RoleModel)
	return ev
}

func report(name string) workflow.Node {
	return workflow.NewFunctionNode(name, func(ctx agent.Context, in callResult) (*session.Event, error) {
		return final(ctx, fmt.Sprintf("%s: %s %s", name, in.Tool, in.Detail)), nil
	}, workflow.NodeConfig{})
}

// planner turns the user's request into a tool call: the scripted plan offline, a model call on the Platform (byo/).
type planner func(agent.Context, string) (toolCall, error)

func buildWorkflow(ts tool.Toolset) (agent.Agent, error) { return buildWorkflowWith(ts, plan) }

func buildWorkflowWith(ts tool.Toolset, planFn planner) (agent.Agent, error) {
	rerun := true
	planN := workflow.NewFunctionNode("plan", planFn, workflow.NodeConfig{})
	approveN := workflow.NewEmittingFunctionNode("approve", approve, workflow.NodeConfig{RerunOnResume: &rerun})
	decideN := workflow.NewFunctionNode("decide", decide, workflow.NodeConfig{})
	callN := workflow.NewFunctionNode("call_tool", callTool(ts), workflow.NodeConfig{})
	rejected := workflow.NewFunctionNode("report_rejected", func(ctx agent.Context, in toolCall) (*session.Event, error) {
		return final(ctx, fmt.Sprintf("report_rejected: a human rejected %s", in.Tool)), nil
	}, workflow.NodeConfig{})

	edges := workflow.NewEdgeBuilder().
		Add(workflow.Start, planN).
		Add(planN, approveN).
		Add(approveN, decideN).
		AddRoute(decideN, callN, workflow.StringRoute("approved")).
		AddRoute(decideN, rejected, workflow.StringRoute("rejected")).
		AddRoute(callN, report("report_ok"), workflow.StringRoute("ok")).
		AddRoute(callN, report("report_denied"), workflow.StringRoute("denied")).
		AddRoute(callN, report("report_blocked"), workflow.StringRoute("blocked")).
		AddRoute(callN, report("report_error"), workflow.Default).
		Build()

	return workflowagent.New(workflowagent.Config{
		Name:        "governed_workflow",
		Description: "A tool node behind agentgateway, a failure route and a human approval.",
		Edges:       edges,
	})
}

// ---------------------------------------------------------------------------
// A scripted model, and an LLM agent with the BeforeTool guard.
// ---------------------------------------------------------------------------

// scriptedModel asks for purge-cache once, then reports the tool result.
type scriptedModel struct{ calls int }

func (m *scriptedModel) Name() string { return "offline/scripted" }

// Capabilities is required since ADK Go v2.9.0 (model.LLM); the zero value claims none.
func (m *scriptedModel) Capabilities() model.Capabilities { return model.Capabilities{} }

func (m *scriptedModel) GenerateContent(_ context.Context, req *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	m.calls++
	var result map[string]any
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			if p != nil && p.FunctionResponse != nil {
				result = p.FunctionResponse.Response
			}
		}
	}
	part := genai.NewPartFromFunctionCall("purge-cache", map[string]any{"cache": "edge"})
	if result != nil {
		part = genai.NewPartFromText(fmt.Sprintf("tool said: %v", result))
	}
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(&model.LLMResponse{
			Content:      &genai.Content{Role: genai.RoleModel, Parts: []*genai.Part{part}},
			TurnComplete: true,
		}, nil)
	}
}

func buildLLMAgent(ts tool.Toolset, m model.LLM, withGuard bool) (agent.Agent, error) {
	cfg := llmagent.Config{
		Name:        "ops_agent",
		Description: "Runs ops tools.",
		Model:       m,
		Instruction: "Use the tools to do what the user asks.",
		Toolsets:    []tool.Toolset{ts},
	}
	if withGuard {
		cfg.BeforeToolCallbacks = []llmagent.BeforeToolCallback{beforeTool}
	}
	return llmagent.New(cfg)
}

// ---------------------------------------------------------------------------
// A small driver: run, and answer a human-input pause when one comes.
// ---------------------------------------------------------------------------

// trace is what a test asserts about one run.
type trace struct {
	Final  string
	Nodes  []string // node names that produced an event, in order
	Routes []string
	Pauses int
}

func drive(ctx context.Context, a agent.Agent, out io.Writer, input string, answers ...string) (trace, error) {
	r, err := runner.New(runner.Config{AppName: "l37", Agent: a, SessionService: session.InMemoryService(), AutoCreateSession: true})
	if err != nil {
		return trace{}, err
	}
	var tr trace
	msg := genai.NewContentFromText(input, genai.RoleUser)
	fmt.Fprintf(out, "user: %s\n", input)
	for {
		var pending *genai.FunctionCall
		for ev, runErr := range r.Run(ctx, "user", "s1", msg, agent.RunConfig{}) {
			if runErr != nil {
				return tr, runErr
			}
			if ev.NodeInfo != nil && ev.NodeInfo.Path != "" {
				leaf := ev.NodeInfo.Path[strings.LastIndexByte(ev.NodeInfo.Path, '/')+1:]
				if i := strings.IndexByte(leaf, '@'); i >= 0 {
					leaf = leaf[:i]
				}
				tr.Nodes = append(tr.Nodes, leaf)
			}
			tr.Routes = append(tr.Routes, ev.Routes...)
			if ev.Content != nil {
				for _, p := range ev.Content.Parts {
					switch {
					case p == nil:
					case p.FunctionCall != nil && p.FunctionCall.Name == workflow.WorkflowInputFunctionCallName:
						pending = p.FunctionCall
						fmt.Fprintf(out, "  PAUSE (a long-running input request): %v\n", p.FunctionCall.Args["message"])
					case p.Text != "":
						tr.Final = strings.TrimSpace(p.Text)
					}
				}
			}
			if s, ok := ev.Output.(string); ok && s != "" {
				tr.Final = s
			}
		}
		if pending == nil {
			fmt.Fprintf(out, "  result: %s\n", tr.Final)
			return tr, nil
		}
		tr.Pauses++
		if len(answers) == 0 {
			fmt.Fprintln(out, "  parked: no answer left")
			return tr, nil
		}
		fmt.Fprintf(out, "  human answers: %s\n", answers[0])
		msg = &genai.Content{Role: genai.RoleUser, Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{
			ID: pending.ID, Name: pending.Name, Response: map[string]any{"response": answers[0]},
		}}}}
		answers = answers[1:]
	}
}

func newGateway(roles ...string) *fakeGateway {
	return &fakeGateway{Roles: roles, Hits: map[string]int{}}
}
