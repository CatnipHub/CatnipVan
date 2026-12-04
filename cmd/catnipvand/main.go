package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Van-Zone/CatnipVan/internal/config"
	"github.com/Van-Zone/CatnipVan/internal/hostbridge"
	"github.com/Van-Zone/CatnipVan/internal/logx"
	"github.com/Van-Zone/CatnipVan/internal/plugin/keyword"
	"github.com/Van-Zone/CatnipVan/internal/plugin/txtlex"
	"github.com/Van-Zone/CatnipVan/internal/rpc"
	"github.com/Van-Zone/CatnipVan/internal/runtime"
)

func main() {
	cfgPath := flag.String("config", "config.json", "path to config.json")
	flag.Parse()

	log := logx.New(os.Stdout)

	if _, err := os.Stat(*cfgPath); os.IsNotExist(err) {
		ex := config.Default()
		if err := ex.Save(*cfgPath); err != nil {
			fmt.Fprintf(os.Stderr, "create config: %v\n", err)
			os.Exit(1)
		}
		log.Info("wrote default config", map[string]any{"path": *cfgPath})
	}

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}
	_ = os.MkdirAll(cfg.DataDir, 0o755)
	_ = os.MkdirAll(filepath.Join(cfg.DataDir, "logs"), 0o755)

	rt := runtime.New(cfg, log)
	rt.CfgPath = *cfgPath
	// Plugins are always registered; their enable flag is toggled at runtime.
	rt.RegisterPlugin(keyword.New(cfg.Keyword))
	rt.RegisterPlugin(txtlex.New(cfg.TxtLex))
	rt.RegisterPlugin(hostbridge.New(cfg.Host, log))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	if err := rt.Start(ctx); err != nil {
		log.Error("runtime start failed", map[string]any{"err": err.Error()})
		os.Exit(1)
	}
	defer rt.Stop(context.Background())

	srv := rpc.New(rt, log, *cfgPath)
	if err := srv.ListenAndServe(ctx, cfg.RPC.Listen); err != nil {
		log.Error("rpc stopped", map[string]any{"err": err.Error()})
	}
}
