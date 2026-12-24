package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"mtsec/link/internal/daemon"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		return
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	d, err := daemon.New("", os.Getenv("MTSEC_PLUGIN_HOST_URL"), os.Getenv("MTSEC_PLUGIN_HOST_TOKEN"), logger)
	if err != nil {
		fmt.Fprintf(os.Stderr, "init link failed: %v\n", err)
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]
	ctx := context.Background()

	switch cmd {
	case "daemon":
		fs := flag.NewFlagSet("daemon", flag.ExitOnError)
		addr := fs.String("addr", d.Store.Snapshot().ListenAddr, "local loopback gateway address")
		_ = fs.Parse(args)
		sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
		defer stop()
		go func() {
			<-sigCtx.Done()
			shutCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_ = d.Shutdown(shutCtx)
		}()
		if err := d.ListenAndServe(*addr); err != nil {
			logger.Info("link daemon stopped", "reason", err)
		}
	case "ls":
		home, _ := os.UserHomeDir()
		fmt.Printf("%-14s %-22s %-10s %-10s %s\n", "AGENT", "NAME", "INSTALLED", "WIRED", "MODEL")
		for _, adp := range d.Adapters {
			st := adp.Detect(home)
			fmt.Printf("%-14s %-22s %-10v %-10v %s\n", st.AgentID, st.DisplayName, st.Installed, st.Wired, st.ActiveModel)
		}
	case "login":
		fs := flag.NewFlagSet("login", flag.ExitOnError)
		cloud := fs.String("cloud", d.Store.Snapshot().CloudURL, "cloud relay url")
		email := fs.String("email", "", "account email")
		pass := fs.String("password", "", "account password")
		_ = fs.Parse(args)
		res, err := d.CloudLogin(ctx, *cloud, *email, *pass, "")
		mustPrint(res, err)
	case "plugin":
		if len(args) == 0 {
			fmt.Println("usage: link plugin [catalog|install <id>|dev-add <file>]")
			return
		}
		switch args[0] {
		case "catalog":
			cat, err := d.Plugins.FetchCloudCatalog(ctx)
			mustPrint(cat, err)
		case "install":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "plugin id required")
				os.Exit(1)
			}
			m, err := d.Plugins.InstallFromCloud(ctx, args[1])
			mustPrint(m, err)
		case "dev-add":
			if len(args) < 2 {
				fmt.Fprintln(os.Stderr, "local plugin file path required")
				os.Exit(1)
			}
			m, err := d.Plugins.InstallLocalDev("", "", args[1], []string{"*"})
			mustPrint(m, err)
		}
	case "wire":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: link wire <claude-code|codex|dsh|opencode> [model]")
			os.Exit(1)
		}
		adp, ok := d.Adapters[args[0]]
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown agent %q\n", args[0])
			os.Exit(1)
		}
		model := ""
		if len(args) > 1 {
			model = args[1]
		}
		home, _ := os.UserHomeDir()
		err := adp.Wire(home, "http://"+d.Store.Snapshot().ListenAddr, "mtsec-local-link", model)
		mustPrint(adp.Detect(home), err)
	case "disconnect":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: link disconnect <claude-code|codex|dsh|opencode>")
			os.Exit(1)
		}
		adp, ok := d.Adapters[args[0]]
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown agent %q\n", args[0])
			os.Exit(1)
		}
		home, _ := os.UserHomeDir()
		mustPrint(map[string]any{"disconnected": args[0]}, adp.Disconnect(home))
	case "status":
		mustPrint(map[string]any{"state": d.Store.Snapshot(), "sharing": d.Sharer.Status()}, nil)
	default:
		printUsage()
	}
}

func mustPrint(v any, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func printUsage() {
	fmt.Println(`MTSEC Link CLI — Lightweight Local AI Gateway & Shared Node Connector
Commands:
  link daemon [--addr 127.0.0.1:3425]           Start local loopback gateway & control API
  link ls                                       List detected Coding Agents & wiring state
  link wire <agent> [model]                     Surgically wire Claude Code / Codex / DSH / OpenCode
  link disconnect <agent>                       Losslessly restore original agent config
  link login --cloud URL --email E --password P Login to Cloud Relay Station (zero-config mode)
  link plugin catalog|install <id>|dev-add <f>  Manage Cloud Signed plugins or local dev debug plugins
  link status                                   Inspect local mode, quotas, and shared node state`)
}
