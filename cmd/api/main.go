package main

import (
	"fmt"
	"os"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/pkg/logger"
)

func main() {
	cfg, err := config.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "config:", err)
		os.Exit(1)
	}
	l := logger.New(cfg.Log.Level, cfg.App.Name, cfg.App.Version, cfg.App.Env)
	if err := app.Run(cfg, l); err != nil {
		l.Error("api exited", "err", err)
		os.Exit(1)
	}
}
