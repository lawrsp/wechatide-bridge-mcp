package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const serverVersion = "0.1.1"

const serverInstructions = `Bridge to WeChat DevTools running on the Windows host. For automation, call open_automation with the project's Windows path before running miniprogram-automator tests (it is idempotent), then pass the returned wsEndpoint to automator.connect(). If the automator closes the automation service, call open_automation again to reopen it. One IDE instance automates one project at a time.

For all other DevTools operations (project windows, login, preview/upload, compile, debug, cloud functions/database), call the wechatide tool with client, tool and args; it runs the wechatide CLI on the Windows host. Read the bundled skill first: call wechatide_skill with no path to list files, or read the wechatide://skill/<path> resources.`

type statusInput struct{}

type openInput struct {
	Project string `json:"project" jsonschema:"absolute Windows path of the mini program project to automate (required)"`
}

func newMCPServer(a *Automation, w *WeChatIDE) (*mcp.Server, error) {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "wechatide-bridge-mcp",
		Version: serverVersion,
	}, &mcp.ServerOptions{Instructions: serverInstructions})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "automation_status",
		Description: "Check whether the WeChat DevTools automation port is open. Returns open, port, the project the bridge opened it for (if known), and the wsEndpoint to pass to miniprogram-automator's connect().",
	}, func(_ context.Context, _ *mcp.CallToolRequest, _ statusInput) (*mcp.CallToolResult, AutomationState, error) {
		state := a.Status()
		log.Printf("automation_status: open=%v port=%d", state.Open, state.Port)
		return nil, state, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "open_automation",
		Description: "Enable the WeChat DevTools automation port for a project by running cli.bat auto with --project and --auto-port. Idempotent: returns immediately if the port is already open. Returns the wsEndpoint to pass to miniprogram-automator's connect(). One project per IDE instance: fails if the port is already open for a different project.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in openInput) (*mcp.CallToolResult, AutomationState, error) {
		log.Printf("open_automation: project=%q", in.Project)
		state, err := a.Open(in.Project)
		if err != nil {
			log.Printf("open_automation failed: %v", err)
			return nil, AutomationState{}, err
		}
		log.Printf("open_automation: open=%v alreadyOpen=%v launched=%v elapsedMs=%d", state.Open, state.AlreadyOpen, state.Launched, state.ElapsedMS)
		return nil, state, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "wechatide",
		Description: "Run one wechatide CLI tool on the Windows host (equivalent to wechatide -c <client> <tool> <args...>). Use this for every WeChat DevTools operation beyond automation. Returns exitCode, stdout, stderr and durationMs; a non-zero exit code is reported as a tool error with the output preserved. Read the bundled skill with wechatide_skill before guessing tool names or flags.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in wechatideInput) (*mcp.CallToolResult, wechatideOutput, error) {
		out, err := w.Run(ctx, in)
		if err != nil {
			log.Printf("wechatide failed: tool=%q: %v", in.Tool, err)
			return nil, wechatideOutput{}, err
		}
		log.Printf("wechatide: client=%q tool=%q exitCode=%d durationMs=%d", in.Client, in.Tool, out.ExitCode, out.DurationMS)
		return &mcp.CallToolResult{IsError: out.ExitCode != 0}, out, nil
	})

	mcp.AddTool(server, &mcp.Tool{
		Name:        "wechatide_skill",
		Description: "List or read the bundled wechatide-skill documentation: the root SKILL.md, the nine scene skills, references and tools.yaml. Call without a path to list every file, then pass a relative path to read one. The same files are exposed as wechatide://skill/<path> resources.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in skillInput) (*mcp.CallToolResult, skillDocument, error) {
		if in.Path == "" {
			files, err := skillFiles()
			if err != nil {
				return nil, skillDocument{}, err
			}
			return nil, skillDocument{Files: files}, nil
		}
		data, err := readSkillFile(in.Path)
		if err != nil {
			return nil, skillDocument{}, err
		}
		return nil, skillDocument{Path: in.Path, Content: string(data)}, nil
	})

	if err := registerSkillResources(server); err != nil {
		return nil, err
	}
	return server, nil
}

// newHTTPHandler serves the MCP streamable HTTP endpoint and a small health
// endpoint used to verify connectivity from Docker.
func newHTTPHandler(a *Automation, w *WeChatIDE) (http.Handler, error) {
	server, err := newMCPServer(a, w)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, nil))
	mux.HandleFunc("/healthz", func(rw http.ResponseWriter, _ *http.Request) {
		state := a.Status()
		rw.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(rw).Encode(map[string]any{
			"ok":             true,
			"autoPort":       state.Port,
			"automationOpen": state.Open,
		})
	})
	return mux, nil
}
