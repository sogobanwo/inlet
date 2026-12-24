package main

import (
	"fmt"
	"os"

	"github.com/jes-labs/inlet/config"
	"github.com/jes-labs/inlet/internal/app"
	"github.com/jes-labs/inlet/pkg/logger"
)

// @title           Inlet API
// @version         1.0
// @description     Customer wallet/transfer API and admin management API.
// @BasePath        /

// @securityDefinitions.apikey ApiKeyAuth
// @in header
// @name Authorization
// @description API key for the /v1 customer surface, sent as "Bearer <key>"

// @securityDefinitions.apikey AdminSessionAuth
// @in header
// @name Authorization
// @description Session token returned by POST /admin/login (adjust `@in`/`@name` to match how AdminSessionAuthMiddleware actually reads it — cookie vs header)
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
