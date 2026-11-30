package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/bridge"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/catalogupdate"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/config"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/knowledge"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/ownership"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/protocol"
	"github.com/mateusmaaia/AzerMind-wow/client-go/internal/transport"
)

func main() { os.Exit(run()) }
func run() int {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "mcp-stdio":
			if err := knowledge.Stdio(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "Local tool service failed. Check the client connection and protocol.")
				return 1
			}
			return 0
		case "doctor":
			return runDoctor(os.Args[2:])
		case "catalog":
			return runCatalog(os.Args[2:])
		case "version":
			fmt.Println(clientVersion())
			return 0
		}
	}
	var conf, project, inject, agent string
	var once, install, managed bool
	flag.StringVar(&conf, "config", "", "Path to bridge/config.json")
	flag.StringVar(&project, "project", "", "Default project folder")
	flag.StringVar(&inject, "inject", "", "Inject a prompt instead of reading the WoW addon")
	flag.StringVar(&agent, "agent", "", "Agent for --inject")
	flag.BoolVar(&once, "once", false, "Process one pending SavedVariables job and exit")
	flag.BoolVar(&install, "install-slots", false, "Create missing addon transport slots")
	flag.BoolVar(&managed, "managed", false, "Watch the parent tray's private shutdown pipe")
	flag.Parse()
	if conf == "" {
		if v := os.Getenv("AZERMIND_CONFIG"); v != "" {
			conf = v
		} else {
			conf = filepath.Join("bridge", "config.json")
		}
	}
	conf, err := filepath.Abs(conf)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot resolve configuration path. Check -config.")
		return 2
	}
	cfg, err := config.Load(conf)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot load client configuration. Check the JSON, addonDir, and default agent.")
		return 2
	}
	lock, err := ownership.Acquire(cfg.AddonDir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot reserve the AzerMind installation lock. Stop the other client or check local port availability.")
		return 2
	}
	defer lock.Close()
	if pending, err := catalogupdate.Pending(cfg.AddonDir); err != nil || pending {
		fmt.Fprintln(os.Stderr, "Catalog recovery is pending. Close WoW and run azermind catalog recover --addons with your AddOns directory.")
		return 1
	}
	if install {
		made, kept, err := transport.InstallSlots(cfg.Transport())
		if err != nil {
			fmt.Fprintln(os.Stderr, "Cannot install reply slots. Check the addon installation and directory permissions.")
			return 1
		}
		fmt.Printf("slots: %d files created, %d kept\n", made, kept)
		return 0
	}
	if project == "" {
		project = os.Getenv("AZERMIND_PROJECT")
	}
	if project == "" {
		project = cfg.DefaultCWD
	}
	if project == "" {
		project, _ = os.Getwd()
	}
	project, err = filepath.Abs(project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot resolve the configured project directory.")
		return 2
	}
	cl, err := bridge.New(cfg, filepath.Dir(conf), project)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Cannot initialize the bridge. Check its saved state and data directory permissions.")
		return 1
	}
	if inject != "" {
		if agent == "" {
			agent = cfg.Agent
		}
		cl.Submit(protocol.Job{ID: cl.State.LastID + 1, Chat: "", Text: inject, Via: "inject", Agent: strings.ToLower(agent)})
		cl.Wait()
		if cl.Failed() {
			return 1
		}
		return 0
	}
	if once {
		cl.PollSavedVariables()
		cl.Wait()
		if cl.Failed() {
			return 1
		}
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if managed {
		go func() {
			in := bufio.NewScanner(os.Stdin)
			for in.Scan() {
				if in.Text() == `{"version":1,"command":"stop"}` {
					break
				}
			}
			stop()
		}()
	}
	fmt.Printf("AzerMind Go bridge | agent: %s\n", cfg.Agent)
	cl.Run(ctx)
	return 0
}
