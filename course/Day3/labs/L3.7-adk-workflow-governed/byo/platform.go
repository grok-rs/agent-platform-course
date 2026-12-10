// L3.7 part 2: the workflow of ../main.go as a kagent `byo` Harness. The Dockerfile puts this file next to main.go
// in place of offline.go. Bootstrap, TaskStore and A2A wiring follow Day 2, L2.3.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	a2atype "github.com/a2aproject/a2a-go/v2/a2a"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/server/adka2a/v2"
	adksession "google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"github.com/kagent-dev/kagent/go/adk/pkg/app"
	"github.com/kagent-dev/kagent/go/adk/pkg/config"
	"github.com/kagent-dev/kagent/go/adk/pkg/session"
	"github.com/kagent-dev/kagent/go/pkg/logging"
)

const planPrompt = `Turn the user's request into ONE tool call. Answer with a JSON object only, no prose and no code fence:
{"tool": "<name>", "args": {...}}
Tools:
- echo: {"text": string}
- get-sum: {"a": number, "b": number}
- purge-cache: {"scope": string}  purges a cache scope
If no other tool fits, use echo with the user's text.`

// modelPlan asks the model for the tool call. The model only proposes: the allowlist, the human and the gateway decide.
func modelPlan(m model.LLM) planner {
	return func(ctx agent.Context, in string) (toolCall, error) {
		req := &model.LLMRequest{
			Contents: []*genai.Content{genai.NewContentFromText(in, genai.RoleUser)},
			Config:   &genai.GenerateContentConfig{SystemInstruction: genai.NewContentFromText(planPrompt, genai.RoleUser)},
		}
		var text strings.Builder
		for resp, err := range m.GenerateContent(ctx, req, false) {
			if err != nil {
				return toolCall{}, fmt.Errorf("plan: %w", err)
			}
			if resp.Content == nil {
				continue
			}
			for _, p := range resp.Content.Parts {
				text.WriteString(p.Text)
			}
		}
		raw := text.String()
		i, j := strings.IndexByte(raw, '{'), strings.LastIndexByte(raw, '}')
		if i < 0 || j < i {
			return toolCall{}, fmt.Errorf("plan: the model returned no JSON object")
		}
		var proposal struct {
			Tool string         `json:"tool"`
			Args map[string]any `json:"args"`
		}
		if err := json.Unmarshal([]byte(raw[i:j+1]), &proposal); err != nil {
			return toolCall{}, fmt.Errorf("plan: %w", err)
		}
		// Approved stays false whatever the model wrote: only the approve node sets it.
		return toolCall{Tool: proposal.Tool, Args: proposal.Args}, nil
	}
}

func run() error {
	ctx := context.Background()
	if err := config.MaterializeFromBootstrap(ctx, "/config"); err != nil {
		return fmt.Errorf("bootstrap: %w", err)
	}
	cfg, err := config.LoadAgentConfig("/config/config.json")
	if err != nil {
		return err
	}
	rt := config.ProcessConfig(cfg)
	logger, err := logging.New(os.Stderr, cmp.Or(rt.GetLogLevel(), "info"))
	if err != nil {
		return err
	}

	m, err := openaimodel.NewModel(ctx, os.Getenv("MODEL_NAME"), &openaimodel.ClientConfig{
		BaseURL: os.Getenv("OPENAI_BASE_URL"),
		API:     openaimodel.APIChatCompletions,
	})
	if err != nil {
		return fmt.Errorf("model: %w", err)
	}
	// The workflow never holds the token: it sends this word and the egress gateway replaces it (EgressPolicy).
	ts, err := platformToolset(os.Getenv("GATEWAY_MCP_URL"), func(context.Context) (string, error) { return "placeholder", nil })
	if err != nil {
		return fmt.Errorf("toolset: %w", err)
	}
	root, err := buildWorkflowWith(ts, modelPlan(m))
	if err != nil {
		return fmt.Errorf("workflow: %w", err)
	}

	// The pause must outlive the process, so the ADK session goes to sqlite on the Actor's durable directory.
	var sessions adksession.Service = adksession.InMemoryService()
	if svc, err := session.NewService(cfg.GetAgent().GetSessionDbUrl()); err != nil {
		return fmt.Errorf("session store: %w", err)
	} else if svc != nil {
		sessions = svc
	} else {
		logger.Warn("no session_db_url: a paused run is lost when the Actor is replaced")
	}

	name := cmp.Or(rt.GetName(), cfg.GetAgent().GetName(), "governed-workflow")
	executor := adka2a.NewExecutor(adka2a.ExecutorConfig{
		RunnerConfig: runner.Config{AppName: name, Agent: root, SessionService: sessions},
	})
	appCfg := app.AppConfig{
		ControlPlaneURL: rt.GetControlPlaneUrl(),
		AgentCard:       a2atype.AgentCard{Name: name, Version: "v0", Capabilities: a2atype.AgentCapabilities{Streaming: true}},
		Port:            fmt.Sprint(cmp.Or(rt.GetPort(), 80)),
		AppName:         name,
		Logger:          logger,
	}
	if n := rt.GetMaxContentLength(); n != 0 {
		appCfg.MaxContentLength = &n
	}
	application, err := app.New(appCfg, executor)
	if err != nil {
		return fmt.Errorf("a2a app: %w", err)
	}
	return application.Run()
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
