package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"
)

const defaultWindowsCLIPath = `C:\Program Files (x86)\Tencent\微信web开发者工具\cli.bat`

const defaultWindowsWeChatIDEPath = `C:\Program Files (x86)\Tencent\微信web开发者工具\wechatide.cmd`

func defaultCLIPath() string {
	if runtime.GOOS == "windows" {
		return defaultWindowsCLIPath
	}
	return "cli"
}

func defaultWeChatIDEPath() string {
	if runtime.GOOS == "windows" {
		return defaultWindowsWeChatIDEPath
	}
	return "wechatide"
}

// main dispatches one webridge command. Everything after the command is
// forwarded to the host unchanged, except for the shared options handled by
// splitOptions.
func main() {
	server, args := parseGlobal(os.Args[1:])
	if len(args) == 0 {
		usage()
		os.Exit(2)
	}
	command, rest := args[0], args[1:]

	switch {
	case command == "serve":
		runServe(rest)
	case command == "skill":
		os.Exit(runSkill(server, rest))
	case command == "health":
		os.Exit(runHealth(server, rest))
	case command == "version" || command == "--version" || command == "-v":
		fmt.Printf("webridge %s\n", serverVersion)
	case command == "help" || command == "--help" || command == "-h":
		usage()
	case command == "automator":
		os.Exit(runNativeCLI(server, "auto", rest))
	case strings.HasPrefix(command, "sync_"):
		os.Exit(runNativeCLI(server, strings.TrimPrefix(command, "sync_"), rest))
	case strings.HasPrefix(command, "cli_") || strings.HasPrefix(command, "ide_"):
		fmt.Fprintln(os.Stderr, `webridge: the cli_*/ide_* prefixes were removed; use "automator" for the automation port and "sync_open"/"sync_close"/"sync_login"/"sync_preview"/"sync_upload"/"sync_quit" for the synchronous operations`)
		os.Exit(2)
	default:
		os.Exit(runWeChatIDE(server, command, rest))
	}
}

// parseGlobal consumes the global options that must precede the command. It
// stops at the first non-option argument, which is the command itself.
func parseGlobal(args []string) (server string, rest []string) {
	for len(args) > 0 {
		switch {
		case args[0] == "--server":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, `webridge: --server requires a value`)
				os.Exit(2)
			}
			server = args[1]
			args = args[2:]
		case strings.HasPrefix(args[0], "--server="):
			server = strings.TrimPrefix(args[0], "--server=")
			args = args[1:]
		default:
			return server, args
		}
	}
	return server, args
}

// runServe starts the bridge on this host. It is the only command that talks
// to the local DevTools CLIs directly; everything else forwards over MCP.
func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "0.0.0.0:8787", "address to listen on; must be reachable from Docker/WSL/LAN")
	cliPath := fs.String("cli-path", defaultCLIPath(), "path of the WeChat DevTools CLI (cli.bat on Windows) on this host")
	autoPort := fs.Int("auto-port", 9420, "default DevTools automation port for automator")
	advertiseHost := fs.String("advertise-host", "", "hostname clients use to reach the automation port; empty derives it from the MCP request Host")
	cliTimeout := fs.Duration("cli-timeout", 120*time.Second, "maximum time for one cli call or for the automation port to open")
	wechatidePath := fs.String("wechatide-path", defaultWeChatIDEPath(), "path of the wechatide CLI on this host")
	wechatideClient := fs.String("wechatide-client", "webridge", "default client name used when a wechatide call omits client")
	wechatideTimeout := fs.Duration("wechatide-timeout", 120*time.Second, "default timeout for one wechatide call")
	_ = fs.Parse(args)

	cli := NewWeChatCLI(*cliPath, *autoPort, *advertiseHost, *cliTimeout)
	wechatide := NewWeChatIDE(*wechatidePath, *wechatideClient, *wechatideTimeout)

	handler, err := newHTTPHandler(cli, wechatide)
	if err != nil {
		log.Fatalf("build mcp server: %v", err)
	}

	server := &http.Server{
		Addr:              *listen,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	log.Printf("webridge %s", serverVersion)
	log.Printf("listening on http://%s (MCP endpoint: /mcp)", *listen)
	log.Printf("devtools cli: %s", *cliPath)
	if *advertiseHost == "" {
		log.Printf("automation port: %d, advertised host: derived from the MCP request Host", *autoPort)
	} else {
		log.Printf("automation port: %d, advertised host: %s", *autoPort, *advertiseHost)
	}
	log.Printf("wechatide CLI: %s (default client: %s)", *wechatidePath, *wechatideClient)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errs := make(chan error, 1)
	go func() { errs <- server.ListenAndServe() }()

	select {
	case err := <-errs:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("shutdown: %v", err)
		}
	}
}
