package main

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connectClient(t *testing.T, endpoint string) *mcp.ClientSession {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	client := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { session.Close() })
	return session
}

func decodeState(t *testing.T, res *mcp.CallToolResult) AutomationState {
	t.Helper()
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	var state AutomationState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", raw, err)
	}
	return state
}

func TestMCPToolsOverStreamableHTTP(t *testing.T) {
	port := freePort(t)
	project := t.TempDir()

	a := NewAutomation(tempCLI(t), port, "host.docker.internal", 2*time.Second)
	listeners := make(chan net.Listener, 1)
	t.Cleanup(func() {
		select {
		case l := <-listeners:
			l.Close()
		default:
		}
	})
	a.run = func(context.Context, []string) (string, error) {
		l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if err != nil {
			return "", err
		}
		listeners <- l
		return "", nil
	}

	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	session := connectClient(t, ts.URL+"/mcp")

	tools, err := session.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	names := make([]string, 0, len(tools.Tools))
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
	}
	if got := strings.Join(names, ","); got != "automation_status,open_automation,wechatide,wechatide_skill" {
		t.Fatalf("tools = %s", got)
	}

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "automation_status"})
	if err != nil {
		t.Fatalf("automation_status: %v", err)
	}
	if res.IsError {
		t.Fatalf("automation_status returned error: %+v", res.Content)
	}
	if state := decodeState(t, res); state.Open || state.Port != port {
		t.Errorf("unexpected status: %+v", state)
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "open_automation",
		Arguments: map[string]any{"project": project},
	})
	if err != nil {
		t.Fatalf("open_automation: %v", err)
	}
	if res.IsError {
		t.Fatalf("open_automation returned error: %+v", res.Content)
	}
	state := decodeState(t, res)
	if !state.Open || !state.Launched || state.AlreadyOpen {
		t.Errorf("unexpected open state: %+v", state)
	}
	if state.Project != project {
		t.Errorf("project = %q, want %q", state.Project, project)
	}
	if want := "ws://host.docker.internal:" + strconv.Itoa(port); state.WSEndpoint != want {
		t.Errorf("wsEndpoint = %q, want %q", state.WSEndpoint, want)
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "open_automation",
		Arguments: map[string]any{"project": project},
	})
	if err != nil {
		t.Fatalf("second open_automation: %v", err)
	}
	if state := decodeState(t, res); !state.Open || !state.AlreadyOpen {
		t.Errorf("second open_automation not idempotent: %+v", state)
	}

	health, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatalf("healthz: %v", err)
	}
	defer health.Body.Close()
	body, _ := io.ReadAll(health.Body)
	var healthBody map[string]any
	if err := json.Unmarshal(body, &healthBody); err != nil {
		t.Fatalf("healthz body %q: %v", body, err)
	}
	if healthBody["ok"] != true || healthBody["automationOpen"] != true {
		t.Errorf("healthz = %s", body)
	}
}

func TestMCPToolError(t *testing.T) {
	port := freePort(t)
	a := NewAutomation(tempCLI(t), port, "host.docker.internal", time.Second)
	a.run = func(context.Context, []string) (string, error) {
		return "Error: not logged in", context.DeadlineExceeded
	}

	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	session := connectClient(t, ts.URL+"/mcp")
	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "open_automation",
		Arguments: map[string]any{"project": t.TempDir()},
	})
	if err != nil {
		t.Fatalf("CallTool: %v", err)
	}
	if !res.IsError {
		t.Fatal("open_automation succeeded, want tool error")
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T", res.Content[0])
	}
	if !strings.Contains(text.Text, "not logged in") {
		t.Errorf("error text = %q", text.Text)
	}
}

func decodeOutput[T any](t *testing.T, res *mcp.CallToolResult) T {
	t.Helper()
	var out T
	raw, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal structured content: %v", err)
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal structured content %s: %v", raw, err)
	}
	return out
}

func TestMCPWeChatIDETool(t *testing.T) {
	a := NewAutomation(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	w := NewWeChatIDE("wechatide", "test-client", time.Second)
	var got []string
	w.run = func(_ context.Context, args []string) (string, string, int, error) {
		got = append([]string(nil), args...)
		return `{"ok":true}`, "", 0, nil
	}
	handler, err := newHTTPHandler(a, w)
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "wechatide",
		Arguments: map[string]any{
			"tool": "check_wechatide_status",
			"args": []any{"--skill-version", "0.3.11"},
		},
	})
	if err != nil {
		t.Fatalf("wechatide: %v", err)
	}
	if res.IsError {
		t.Fatalf("wechatide returned error: %+v", res.Content)
	}
	out := decodeOutput[wechatideOutput](t, res)
	if out.ExitCode != 0 || out.Stdout != `{"ok":true}` {
		t.Errorf("unexpected output: %+v", out)
	}
	want := "-c test-client check_wechatide_status --skill-version 0.3.11"
	if joined := strings.Join(got, " "); joined != want {
		t.Errorf("args = %q, want %q", joined, want)
	}

	w.run = func(context.Context, []string) (string, string, int, error) {
		return "", "Error: upload rejected", 2, nil
	}
	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "wechatide",
		Arguments: map[string]any{"tool": "upload", "client": "Cursor"},
	})
	if err != nil {
		t.Fatalf("wechatide upload: %v", err)
	}
	if !res.IsError {
		t.Fatal("non-zero exit was not reported as a tool error")
	}
	failed := decodeOutput[wechatideOutput](t, res)
	if failed.ExitCode != 2 || failed.Stderr != "Error: upload rejected" {
		t.Errorf("unexpected failed output: %+v", failed)
	}
}

func TestMCPSkillResources(t *testing.T) {
	a := NewAutomation(tempCLI(t), freePort(t), "host.docker.internal", time.Second)
	handler, err := newHTTPHandler(a, NewWeChatIDE("wechatide", "test-client", time.Second))
	if err != nil {
		t.Fatalf("newHTTPHandler: %v", err)
	}
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	session := connectClient(t, ts.URL+"/mcp")

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "wechatide_skill"})
	if err != nil {
		t.Fatalf("wechatide_skill: %v", err)
	}
	list := decodeOutput[skillDocument](t, res)
	if len(list.Files) != 25 {
		t.Fatalf("files = %d, want 25: %v", len(list.Files), list.Files)
	}
	for _, want := range []string{"SKILL.md", "skills/automator/SKILL.md", "wechatide-tools/references/tools.yaml"} {
		if !containsString(list.Files, want) {
			t.Errorf("files missing %q", want)
		}
	}

	res, err = session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "wechatide_skill",
		Arguments: map[string]any{"path": "SKILL.md"},
	})
	if err != nil {
		t.Fatalf("read SKILL.md: %v", err)
	}
	root := decodeOutput[skillDocument](t, res)
	if !strings.Contains(root.Content, "通过 bridge 调用") {
		t.Errorf("root skill does not describe the bridge: %q", root.Content[:200])
	}

	resources, err := session.ListResources(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListResources: %v", err)
	}
	if len(resources.Resources) != 25 {
		t.Fatalf("resources = %d, want 25", len(resources.Resources))
	}
	uri := "wechatide://skill/skills/automator/SKILL.md"
	if !containsResource(resources.Resources, uri) {
		t.Fatalf("resource %q not listed", uri)
	}
	read, err := session.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: uri})
	if err != nil {
		t.Fatalf("ReadResource: %v", err)
	}
	if len(read.Contents) != 1 || !strings.Contains(read.Contents[0].Text, "bridge 环境") {
		t.Errorf("unexpected resource contents: %+v", read.Contents)
	}
}

func containsString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func containsResource(items []*mcp.Resource, uri string) bool {
	for _, item := range items {
		if item.URI == uri {
			return true
		}
	}
	return false
}
