package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const defaultServerURL = "http://127.0.0.1:8787/mcp"

// resolveServer applies the precedence command-line flag > WEBRIDGE_SERVER >
// local default.
func resolveServer(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	if env := os.Getenv("WEBRIDGE_SERVER"); env != "" {
		return env
	}
	return defaultServerURL
}

// callTool opens a short-lived MCP streamable HTTP session, invokes one tool
// and closes the session. webridge is request/response only, so it does not
// keep the standalone SSE stream open.
func callTool(ctx context.Context, endpoint, tool string, args map[string]any) (*mcp.CallToolResult, error) {
	client := mcp.NewClient(&mcp.Implementation{Name: "webridge", Version: serverVersion}, nil)
	transport := &mcp.StreamableClientTransport{
		Endpoint:             endpoint,
		DisableStandaloneSSE: true,
	}
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		return nil, fmt.Errorf("connect to %s: %w", endpoint, err)
	}
	defer session.Close()

	res, err := session.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return nil, fmt.Errorf("%s failed: %w", tool, err)
	}
	return res, nil
}

// renderResult prints the structured result as JSON. For a forwarded CLI
// command it exits with the remote exit code, so webridge can be used in
// scripts the same way as the underlying CLI.
func renderResult(res *mcp.CallToolResult) int {
	if res.StructuredContent != nil {
		out, err := json.MarshalIndent(res.StructuredContent, "", "  ")
		if err != nil {
			return printError(fmt.Errorf("encode result: %w", err))
		}
		fmt.Println(string(out))
	} else if text := firstText(res); text != "" && !res.IsError {
		fmt.Println(text)
	}

	if !res.IsError {
		return 0
	}
	if text := firstText(res); text != "" && res.StructuredContent == nil {
		fmt.Fprintln(os.Stderr, text)
	}
	if m, ok := res.StructuredContent.(map[string]any); ok {
		if v, ok := m["exitCode"].(float64); ok && int(v) != 0 {
			return int(v)
		}
	}
	return 1
}

func printError(err error) int {
	out, _ := json.MarshalIndent(map[string]string{"error": err.Error()}, "", "  ")
	fmt.Fprintln(os.Stderr, string(out))
	return 1
}

func firstText(res *mcp.CallToolResult) string {
	for _, content := range res.Content {
		if text, ok := content.(*mcp.TextContent); ok && text.Text != "" {
			return text.Text
		}
	}
	return ""
}

func commandTimeout(seconds int) time.Duration {
	if seconds <= 0 {
		return 300 * time.Second
	}
	return time.Duration(seconds) * time.Second
}
