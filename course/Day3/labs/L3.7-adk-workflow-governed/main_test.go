package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool/mcptoolset"
)

func runWorkflow(t *testing.T, g *fakeGateway, req string, answers ...string) trace {
	t.Helper()
	ctx := context.Background()
	ts, err := connect(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ts.(io.Closer).Close() })
	wf, err := buildWorkflow(ts)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := drive(ctx, wf, io.Discard, req, answers...)
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestApprovedAdminPurges(t *testing.T) {
	g := newGateway("mcp-user", "mcp-admin")
	tr := runWorkflow(t, g, "purge the edge cache", "approve")
	if tr.Pauses != 1 || g.Count("purge-cache") != 1 || !strings.HasPrefix(tr.Final, "report_ok") {
		t.Fatalf("pauses=%d hits=%d final=%q", tr.Pauses, g.Count("purge-cache"), tr.Final)
	}
}

func TestGatewayDenialRoutesToFailureNode(t *testing.T) {
	g := newGateway("mcp-user")
	tr := runWorkflow(t, g, "purge the edge cache", "approve")
	if !slices.Contains(tr.Routes, "denied") || !strings.HasPrefix(tr.Final, "report_denied") {
		t.Fatalf("routes=%v final=%q", tr.Routes, tr.Final)
	}
	if g.Count("purge-cache") != 0 {
		t.Fatal("the denied tool must not have run on the server")
	}
}

func TestHumanRejectionStopsBeforeTheTool(t *testing.T) {
	g := newGateway("mcp-user", "mcp-admin")
	tr := runWorkflow(t, g, "purge the edge cache", "reject")
	if !strings.HasPrefix(tr.Final, "report_rejected") || g.Count("purge-cache") != 0 {
		t.Fatalf("final=%q hits=%d", tr.Final, g.Count("purge-cache"))
	}
}

func TestParkedWithoutAnAnswer(t *testing.T) {
	g := newGateway("mcp-user", "mcp-admin")
	tr := runWorkflow(t, g, "purge the edge cache")
	if tr.Pauses != 1 || g.Count("purge-cache") != 0 {
		t.Fatalf("pauses=%d hits=%d", tr.Pauses, g.Count("purge-cache"))
	}
}

func TestSafeToolNeedsNoApproval(t *testing.T) {
	g := newGateway("mcp-user")
	tr := runWorkflow(t, g, "add 2 and 3")
	if tr.Pauses != 0 || !strings.Contains(tr.Final, "5") {
		t.Fatalf("pauses=%d final=%q", tr.Pauses, tr.Final)
	}
}

func TestGuardTable(t *testing.T) {
	cases := []struct {
		name     string
		approved bool
		blocked  bool
	}{
		{"echo", false, false},
		{"purge-cache", false, true},
		{"purge-cache", true, false},
		{"drop-database", true, true},
	}
	for _, c := range cases {
		err := guard(c.name, c.approved)
		if (err != nil) != c.blocked || (err != nil && !errors.Is(err, errBlocked)) {
			t.Errorf("guard(%q, %v) = %v", c.name, c.approved, err)
		}
	}
}

func runLLMAgent(t *testing.T, g *fakeGateway, withGuard bool) trace {
	t.Helper()
	ctx := context.Background()
	ts, err := connect(ctx, g)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ts.(io.Closer).Close() })
	a, err := buildLLMAgent(ts, &scriptedModel{}, withGuard)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := drive(ctx, a, io.Discard, "purge the edge cache")
	if err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestBeforeToolGuardSkipsTheCall(t *testing.T) {
	g := newGateway("mcp-user", "mcp-admin") // the gateway would allow it
	tr := runLLMAgent(t, g, true)
	if g.Count("purge-cache") != 0 || !strings.Contains(tr.Final, "in-process guard") {
		t.Fatalf("hits=%d final=%q", g.Count("purge-cache"), tr.Final)
	}
}

func TestWithoutTheGuardTheGatewayIsTheAuthority(t *testing.T) {
	admin := newGateway("mcp-user", "mcp-admin")
	runLLMAgent(t, admin, false)
	if admin.Count("purge-cache") != 1 {
		t.Fatal("admin without the guard should reach the tool")
	}
	user := newGateway("mcp-user")
	tr := runLLMAgent(t, user, false)
	if user.Count("purge-cache") != 0 {
		t.Fatalf("the gateway must deny a user; final=%q", tr.Final)
	}
}

// An MCP server over real HTTP records the Authorization header it receives.
// This is the ADK half of "which identity does the call carry": whatever the
// provider returns is what the gateway sees.
func TestEndpointAuthPutsTheBearerTokenOnTheWire(t *testing.T) {
	var seen []string
	srv := mcp.NewServer(&mcp.Implementation{Name: "course-tools", Version: "0.0.1"}, nil)
	type in struct {
		Text string `json:"text"`
	}
	mcp.AddTool(srv, &mcp.Tool{Name: "echo", Description: "Echo."},
		func(_ context.Context, _ *mcp.CallToolRequest, a in) (*mcp.CallToolResult, toolOut, error) {
			return nil, toolOut{Result: a.Text}, nil
		})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		h.ServeHTTP(w, r)
	}))
	defer ts.Close()

	set, err := platformToolset(ts.URL, func(context.Context) (string, error) { return "alice-jwt", nil })
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = set.(io.Closer).Close() }()
	mock := agent.NewStrictContextMock(context.Background())
	tools, err := set.Tools(&mock)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 1 || len(seen) == 0 {
		t.Fatalf("tools=%d requests=%d", len(tools), len(seen))
	}
	for _, h := range seen {
		if h != "Bearer alice-jwt" {
			t.Fatalf("Authorization = %q", h)
		}
	}
}

// TestHiddenToolRoutesToDenied: the real gateway does not answer "denied"; it leaves the tool out of tools/list.
func TestHiddenToolRoutesToDenied(t *testing.T) {
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "gateway-view-of-bob", Version: "0.0.1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "echo", Description: "Echo text."},
		func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, toolOut, error) {
			return nil, toolOut{}, nil
		})
	serverSide, clientSide := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverSide, nil); err != nil {
		t.Fatal(err)
	}
	ts, err := mcptoolset.New(mcptoolset.Config{Transport: clientSide})
	if err != nil {
		t.Fatal(err)
	}
	wf, err := buildWorkflow(ts)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := drive(ctx, wf, io.Discard, "purge the edge cache", "approve")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(tr.Final, "report_denied") {
		t.Fatalf("final = %q, want report_denied", tr.Final)
	}
}

func TestClassifyGatewayUnknownResource(t *testing.T) {
	if got := classify(errors.New("calling tools/call: unknown resource")); got != "denied" {
		t.Fatalf("classify = %q, want denied", got)
	}
}
