package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net/http"
	"os/signal"
	"runtime"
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

func main() {
	listen := flag.String("listen", "0.0.0.0:8787", "address to listen on; must be reachable from Docker/WSL/LAN")
	cliPath := flag.String("cli-path", defaultCLIPath(), "path of the WeChat DevTools CLI (cli.bat on Windows) on this host")
	autoPort := flag.Int("auto-port", 9420, "default DevTools automation port for cli auto")
	advertiseHost := flag.String("advertise-host", "", "hostname clients use to reach the automation port; empty derives it from the MCP request Host")
	cliTimeout := flag.Duration("cli-timeout", 120*time.Second, "maximum time for one cli call or for the automation port to open")
	wechatidePath := flag.String("wechatide-path", defaultWeChatIDEPath(), "path of the wechatide CLI on this host")
	wechatideClient := flag.String("wechatide-client", "wechatide-bridge-mcp", "default client name used when a wechatide call omits client")
	wechatideTimeout := flag.Duration("wechatide-timeout", 120*time.Second, "default timeout for one wechatide call")
	flag.Parse()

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

	log.Printf("wechatide-bridge-mcp %s", serverVersion)
	log.Printf("listening on http://%s (MCP endpoint: /mcp)", *listen)
	log.Printf("devtools cli: %s", *cliPath)
	if *advertiseHost == "" {
		log.Printf("automation port: %d, advertised host: derived from the MCP request Host", *autoPort)
	} else {
		log.Printf("automation port: %d, advertised host: %s", *autoPort, *advertiseHost)
	}
	log.Printf("wechatide CLI: %s (default client: %s)", *wechatidePath, *wechatideClient)
	log.Printf("pass --project on each cli auto call")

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
