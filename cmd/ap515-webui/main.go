// Command ap515-webui serves the AP515 web UI, or runs a one-shot
// status check with -once.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/flakesonnix/ap515-webui/internal/ap515"
	"github.com/flakesonnix/ap515-webui/internal/config"
	"github.com/flakesonnix/ap515-webui/internal/server"
	"github.com/flakesonnix/ap515-webui/internal/store"
	"github.com/flakesonnix/ap515-webui/internal/webui"
)

func main() {
	// Env first, flags second: flag defaults are the env-derived values
	// from config.FromEnv, so explicit flags win and unset flags keep
	// env/defaults. Listen defaults to loopback (127.0.0.1:8915);
	// deployment puts a reverse proxy in front.
	cfg0 := config.FromEnv()
	listen := flag.String("listen", cfg0.Listen, "listen address")
	apURL := flag.String("ap-url", cfg0.APURL, "AP base URL")
	apUser := flag.String("ap-user", cfg0.APUser, "AP admin user")
	stateDir := flag.String("state-dir", cfg0.StateDir, "state directory")
	token := flag.String("token", cfg0.Token, "API token (empty = no auth)")
	mock := flag.Bool("mock", cfg0.Mock, "use in-memory mock AP client")
	timeout := flag.Duration("timeout", cfg0.Timeout, "per-request AP timeout")
	once := flag.Bool("once", false, "run one status check, print JSON and exit")
	showVersion := flag.Bool("version", false, "print version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("ap515-webui %s\n", server.Version)
		return
	}

	cfg := config.Config{
		Listen:   *listen,
		APURL:    *apURL,
		APUser:   *apUser,
		Token:    *token,
		StateDir: *stateDir,
		Mock:     *mock,
		Timeout:  *timeout,
	}

	st := store.New(cfg.StateDir)
	var client ap515.APClient
	if cfg.Mock {
		// Mock starts from stored desired when present, else the homelab
		// DefaultDesired (mireo) config.
		initial := ap515.DefaultDesired()
		if d, found, err := st.Desired(); err == nil && found {
			initial = d
		}
		client = ap515.NewMockClient(initial)
	} else {
		client = ap515.NewRealClient(cfg.APURL, cfg.APUser, nil)
	}

	if *once {
		ctx, cancel := context.WithTimeout(context.Background(), max(cfg.Timeout, 30*time.Second))
		defer cancel()
		sec := cfg.Secrets()
		networkText, nErr := client.Show(ctx, "show network", sec)
		runningText, rErr := client.Show(ctx, "show running-config", sec)

		firstErr := ""
		if nErr != nil {
			firstErr = ap515.RedactSecrets(nErr.Error(), sec)
		} else if rErr != nil {
			firstErr = ap515.RedactSecrets(rErr.Error(), sec)
		}

		network := []ap515.SSIDStatus{}
		if nErr == nil {
			if parsed := ap515.ParseShowNetwork(networkText); parsed != nil {
				network = parsed
			}
		}

		out := struct {
			Reachable   bool                `json:"reachable"`
			Mock        bool                `json:"mock"`
			APURL       string              `json:"apUrl"`
			CheckedAt   string              `json:"checkedAt"`
			Error       string              `json:"error"`
			ShowNetwork string              `json:"showNetwork"`
			Network     []ap515.SSIDStatus  `json:"network"`
			Running     ap515.RunningConfig `json:"running"`
		}{
			Reachable:   nErr == nil && rErr == nil,
			Mock:        cfg.Mock,
			APURL:       cfg.APURL,
			CheckedAt:   time.Now().UTC().Format(time.RFC3339),
			Error:       firstErr,
			ShowNetwork: ap515.RedactSecrets(networkText, sec),
			Network:     network,
			Running:     ap515.ParseRunningConfig(runningText),
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(out)
		if nErr != nil || rErr != nil {
			os.Exit(1)
		}
		return
	}

	srv := server.New(cfg, client, st, webui.FS)
	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	slog.Info("ap515-webui starting",
		"version", server.Version,
		"listen", cfg.Listen,
		"mock", cfg.Mock,
		"apUrl", cfg.APURL,
		"tokenEnabled", cfg.Token != "",
	)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		stop()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpServer.Shutdown(shutdownCtx)
	}()

	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("ap515-webui failed", "error", err)
		os.Exit(1)
	}
}
