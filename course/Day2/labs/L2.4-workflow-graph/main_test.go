// Day 2 / L2.4 - graph validation tests. They compile graphs and check what the ADK validator accepts
// and rejects; they do not run the graph (no model, no network).
package main

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"strings"
	"testing"

	"google.golang.org/genai"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/adk/v2/workflow"
)

func fn(name string) *workflow.FunctionNode {
	return workflow.NewFunctionNode(name, func(_ agent.Context, in string) (string, error) { return in, nil }, workflow.NodeConfig{})
}

func TestLabGraphIsValid(t *testing.T) {
	if _, err := newAgent(nil); err != nil {
		t.Fatalf("lab graph rejected: %v", err)
	}
}

// Rule: fan-in to a non-join node over unconditional edges is rejected.
func TestFanInWithoutJoinIsRejected(t *testing.T) {
	a, b, c := fn("a"), fn("b"), fn("c")
	_, err := workflow.New("bad-fanin", []workflow.Edge{
		{From: workflow.Start, To: a}, {From: workflow.Start, To: b},
		{From: a, To: c}, {From: b, To: c},
	})
	if !errors.Is(err, workflow.ErrUnsupportedFanIn) {
		t.Fatalf("want ErrUnsupportedFanIn, got %v", err)
	}
}

// Rule: an unconditional loop is rejected; a loop needs a conditional (routed) back-edge.
func TestUnconditionalLoopIsRejected(t *testing.T) {
	a, b := fn("a"), fn("b")
	_, err := workflow.New("bad-loop", []workflow.Edge{
		{From: workflow.Start, To: a}, {From: a, To: b}, {From: b, To: a},
	})
	if !errors.Is(err, workflow.ErrUnconditionalCycle) {
		t.Fatalf("want ErrUnconditionalCycle, got %v", err)
	}
}

// Rule: a task-mode LlmAgent cannot be a static graph node.
func TestTaskModeNodeIsRejected(t *testing.T) {
	la, err := llmagent.New(llmagent.Config{Name: "doer", Mode: llmagent.ModeTask})
	if err != nil {
		t.Fatal(err)
	}
	n, err := workflow.NewAgentNode(la, workflow.NodeConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := workflow.New("bad-task", []workflow.Edge{{From: workflow.Start, To: n}}); err == nil {
		t.Fatal("task-mode agent node accepted")
	}
}

// Rule: every node must be reachable from START.
func TestUnreachableNodeIsRejected(t *testing.T) {
	a, orphan1, orphan2 := fn("a"), fn("o1"), fn("o2")
	_, err := workflow.New("bad-reach", []workflow.Edge{
		{From: workflow.Start, To: a}, {From: orphan1, To: orphan2},
	})
	if err == nil {
		t.Fatal("unreachable nodes accepted")
	}
}

// --- Part B: the LLM classifier variant, driven by a fake model (no network) ---

// fakeModel is a model.LLM that always answers with the same text and counts the calls.
type fakeModel struct {
	reply string
	calls int
}

func (*fakeModel) Name() string                     { return "fake" }
func (*fakeModel) Capabilities() model.Capabilities { return model.Capabilities{} }
func (f *fakeModel) GenerateContent(_ context.Context, _ *model.LLMRequest, _ bool) iter.Seq2[*model.LLMResponse, error] {
	f.calls++
	return func(yield func(*model.LLMResponse, error) bool) {
		yield(&model.LLMResponse{Content: genai.NewContentFromText(f.reply, genai.RoleModel)}, nil)
	}
}

// runGraph sends one user message through the LLM variant and returns the node names that produced events
// plus all event outputs rendered as text.
func runGraph(t *testing.T, llm model.LLM, msg string) (nodes map[string]bool, outputs string) {
	t.Helper()
	root, err := newAgent(llm)
	if err != nil {
		t.Fatalf("newAgent(llm): %v", err)
	}
	r, err := runner.New(runner.Config{
		AppName:           "l24",
		Agent:             root,
		SessionService:    session.InMemoryService(),
		AutoCreateSession: true,
	})
	if err != nil {
		t.Fatalf("runner.New: %v", err)
	}
	nodes = map[string]bool{}
	var sb strings.Builder
	for ev, err := range r.Run(t.Context(), "u", "s", genai.NewContentFromText(msg, genai.RoleUser), agent.RunConfig{}) {
		if err != nil {
			t.Fatalf("run: %v", err)
		}
		if ev == nil {
			continue
		}
		if ev.NodeInfo != nil {
			nodes[ev.NodeInfo.Path] = true
		}
		fmt.Fprintf(&sb, "%s|%v|%v\n", ev.Author, ev.Output, ev.Routes)
	}
	return nodes, sb.String()
}

func TestLLMGraphIsValid(t *testing.T) {
	if _, err := newAgent(&fakeModel{reply: "OTHER"}); err != nil {
		t.Fatalf("LLM variant rejected: %v", err)
	}
}

// The fake model says BUG although the text mentions an invoice: the route follows the model, not the keywords.
func TestLLMClassifierDrivesTheRoute(t *testing.T) {
	fm := &fakeModel{reply: "BUG"}
	_, out := runGraph(t, fm, "refund for invoice 42")
	if fm.calls == 0 {
		t.Fatal("the LLM node never called the model")
	}
	if !strings.Contains(out, "bug queue: refund for invoice 42") {
		t.Fatalf("want the BUG branch, got events:\n%s", out)
	}
	if strings.Contains(out, "policy:") {
		t.Fatalf("REFUND branch ran as well:\n%s", out)
	}
}

func TestLLMClassifierRefundBranch(t *testing.T) {
	_, out := runGraph(t, &fakeModel{reply: "REFUND"}, "please help")
	if !strings.Contains(out, "policy:") || !strings.Contains(out, "history:") {
		t.Fatalf("want both parallel checks on the REFUND branch, got:\n%s", out)
	}
}

// A model that ignores the one-word contract falls through to OTHER.
func TestLLMClassifierOffScriptFallsToOther(t *testing.T) {
	_, out := runGraph(t, &fakeModel{reply: "Sure! This looks like a billing question."}, "hello")
	if !strings.Contains(out, "general queue: hello") {
		t.Fatalf("want the OTHER branch, got:\n%s", out)
	}
}

func TestNormalizeKey(t *testing.T) {
	for in, want := range map[string]string{"REFUND": "REFUND", " bug. ": "BUG", "`Other`": "OTHER", "banana": "OTHER", "": "OTHER"} {
		if got := normalizeKey(in); got != want {
			t.Errorf("normalizeKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// --- Homework: the conditional loop back from the approval to prepare ---

func TestDecideRoute(t *testing.T) {
	for reply, want := range map[string]string{"retry": "RETRY", " Retry\n": "RETRY", "yes": "DONE", "no": "DONE", "": "DONE", "retry later": "DONE"} {
		if got := decideRoute(reply); got != want {
			t.Errorf("decideRoute(%q) = %q, want %q", reply, got, want)
		}
	}
}

// Three retries, then yes: each retry must re-run both checks on the ORIGINAL request and ask again;
// only the final answer finishes the refund.
func TestRetryLoopsBackToPrepare(t *testing.T) {
	root, err := newAgent(nil)
	if err != nil {
		t.Fatal(err)
	}
	r, err := runner.New(runner.Config{
		AppName: "l24", Agent: root, SessionService: session.InMemoryService(), AutoCreateSession: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	// turn sends one message and returns the event outputs and the pending approval call, if any.
	turn := func(msg *genai.Content) (string, *genai.FunctionCall) {
		t.Helper()
		var out strings.Builder
		var ask *genai.FunctionCall
		for ev, err := range r.Run(t.Context(), "u", "s", msg, agent.RunConfig{}) {
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if ev == nil {
				continue
			}
			fmt.Fprintf(&out, "%v\n", ev.Output)
			if ev.Content == nil {
				continue
			}
			for _, p := range ev.Content.Parts {
				if p.FunctionCall != nil {
					ask = p.FunctionCall
				}
			}
		}
		return out.String(), ask
	}
	answer := func(ask *genai.FunctionCall, reply string) *genai.Content {
		return &genai.Content{Role: genai.RoleUser, Parts: []*genai.Part{{FunctionResponse: &genai.FunctionResponse{
			ID: ask.ID, Name: ask.Name, Response: map[string]any{"payload": reply},
		}}}}
	}

	const request = "refund for invoice 42"
	_, ask := turn(genai.NewContentFromText(request, genai.RoleUser))
	if ask == nil {
		t.Fatal("no approval requested")
	}
	for i := range 3 {
		out, next := turn(answer(ask, "retry"))
		for _, check := range []string{"policy:", "history:"} {
			if !strings.Contains(out, check) {
				t.Fatalf("retry %d: %s check did not run again:\n%s", i+1, check, out)
			}
		}
		if !strings.Contains(out, "(request: "+request+")") {
			t.Fatalf("retry %d: the original request was lost:\n%s", i+1, out)
		}
		if strings.Contains(out, "refund issued") || strings.Contains(out, "refund declined") {
			t.Fatalf("retry %d finished the refund:\n%s", i+1, out)
		}
		if next == nil {
			t.Fatalf("retry %d: no new approval request:\n%s", i+1, out)
		}
		ask = next
	}
	if out, _ := turn(answer(ask, "yes")); !strings.Contains(out, "refund issued") {
		t.Fatalf("want the refund issued after yes, got:\n%s", out)
	}
}
