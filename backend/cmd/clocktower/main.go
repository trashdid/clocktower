package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/dockerhealth"
	"github.com/clocktower/clocktower/internal/prefs"
	"github.com/clocktower/clocktower/internal/server"
	"github.com/clocktower/clocktower/internal/statusfiles"
	"github.com/clocktower/clocktower/internal/telemetry"
	"github.com/clocktower/clocktower/internal/webui"
	"github.com/clocktower/clocktower/internal/widgets"
)

const (
	healthcheckTimeout = 3 * time.Second
	shutdownTimeout    = 10 * time.Second
)

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.LookupEnv, os.Stdout, os.Stderr))
}

func run(
	parentCtx context.Context,
	args []string,
	lookup func(string) (string, bool),
	stdout, stderr io.Writer,
) int {
	fs := flag.NewFlagSet("clocktower", flag.ContinueOnError)
	fs.SetOutput(stderr)
	healthcheck := fs.Bool("healthcheck", false, "query /healthz and exit 0 when healthy")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	if *healthcheck {
		addr := config.DefaultAddr
		if raw, ok := lookup("CLOCKTOWER_ADDR"); ok && strings.TrimSpace(raw) != "" {
			addr = strings.TrimSpace(raw)
		}
		if err := runHealthcheck(parentCtx, addr, &http.Client{Timeout: healthcheckTimeout}); err != nil {
			_, _ = fmt.Fprintf(stderr, "healthcheck failed: %v\n", err)
			return 1
		}
		return 0
	}

	logger := slog.New(slog.NewJSONHandler(stdout, nil))

	cfg, err := config.LoadFromEnv(lookup)
	if err != nil {
		logger.Error("failed to load configuration", slog.String("error", err.Error()))
		return 1
	}

	router, err := buildRouter(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize router", slog.String("error", err.Error()))
		return 1
	}
	srv := newHTTPServer(cfg.Addr, router)

	sigCtx, stop := signal.NotifyContext(parentCtx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	return serveWithGracefulShutdown(sigCtx, srv, logger, shutdownTimeout)
}

func buildRouter(cfg config.Config, logger *slog.Logger) (http.Handler, error) {
	authenticator, err := auth.NewAuthenticator(cfg, auth.WithLogger(logger))
	if err != nil {
		return nil, fmt.Errorf("init authenticator: %w", err)
	}
	widgetEngine, err := widgets.NewEngine(widgets.Options{
		WidgetsDir:        cfg.WidgetsDir,
		DefaultStaleAfter: cfg.WidgetDefaultStaleAfter,
		DefaultTTL:        cfg.WidgetDefaultTTL,
		HTTPTimeout:       cfg.WidgetHTTPTimeout,
		MaxBodyBytes:      cfg.WidgetMaxBodyBytes,
		MediaMaxBytes:     cfg.WidgetMediaMaxBytes,
		MediaCacheBytes:   cfg.WidgetMediaCacheBytes,
		MediaRefSecret:    cfg.OIDCSessionSecret,
		Logger:            logger,
	})
	if err != nil {
		return nil, fmt.Errorf("init widget engine: %w", err)
	}
	return server.NewRouter(server.Dependencies{
		Config:    cfg,
		Logger:    logger,
		Auth:      authenticator,
		Catalog:   catalog.NewCatalog(cfg.ServicesConfigPath, logger),
		Icons:     catalog.NewIconHandler(cfg.IconsDir, logger),
		CustomCSS: catalog.NewCustomCSSHandler(cfg.CustomCSSPath, logger),
		ContainerHealth: dockerhealth.NewProvider(dockerhealth.Options{
			BaseURL:  cfg.DockerProxyURL,
			CacheTTL: cfg.DockerCacheTTL,
			Logger:   logger,
		}),
		Telemetry: telemetry.NewTelemetryProvider(telemetry.TelemetryOptions{
			ProcPath:          cfg.ProcPath,
			StorageProbePath:  cfg.StorageProbePath,
			ThermalPath:       cfg.ThermalPath,
			NetStatsPath:      cfg.NetStatsPath,
			TelemetryJSONPath: cfg.TelemetryJSONPath,
			ExtraJSONPath:     cfg.TelemetryExtraJSONPath,
			ExtraStaleAfter:   cfg.TelemetryExtraStaleAfter,
			Logger:            logger,
		}),
		Weather: telemetry.NewWeatherProvider(telemetry.WeatherOptions{
			URL:          cfg.WeatherURL,
			Lat:          cfg.WeatherLat,
			Lon:          cfg.WeatherLon,
			LocationName: cfg.WeatherLocationName,
			CacheTTL:     cfg.WeatherCacheTTL,
			Logger:       logger,
		}),
		MediaHighlights: statusfiles.NewMediaHighlightsAdapter(statusfiles.MediaHighlightsOptions{
			Dir:        cfg.MediaHighlightsDir,
			StaleAfter: cfg.MediaStaleAfter,
			StatsURL:   cfg.MediaStatsURL,
			WrappedURL: cfg.MediaWrappedURL,
			Logger:     logger,
		}),
		Security: statusfiles.NewSecurityAdapter(statusfiles.SecurityOptions{
			Path:       cfg.SecurityStatusPath,
			StaleAfter: cfg.SecurityStaleAfter,
			Logger:     logger,
		}),
		Backup: statusfiles.NewBackupAdapter(statusfiles.BackupOptions{
			Path:       cfg.BackupStatusPath,
			StaleAfter: cfg.BackupStaleAfter,
			Logger:     logger,
		}),
		Updates: statusfiles.NewUpdatesAdapter(statusfiles.UpdatesOptions{
			StatusPath:      cfg.UpdatesStatusPath,
			StaleAfter:      cfg.UpdatesStaleAfter,
			TriggerPath:     cfg.UpdatesTriggerPath,
			TriggerCooldown: cfg.UpdatesTriggerCooldown,
			Logger:          logger,
		}),
		AdminActions: statusfiles.NewAdminActionsAdapter(statusfiles.ActionsOptions{
			TriggersDir: cfg.TriggersDir,
			Logger:      logger,
		}),
		Prefs: prefs.NewStore(prefs.Options{
			Dir:    cfg.PrefsDir,
			Logger: logger,
		}),
		Widgets: widgetEngine,
		WebUI:   webui.NewHandler(),
	}), nil
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

func serveWithGracefulShutdown(ctx context.Context, srv *http.Server, logger *slog.Logger, timeout time.Duration) int {
	errCh := make(chan error, 1)
	go func() {
		logger.Info("clocktower server starting", slog.String("addr", srv.Addr))
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server error", slog.String("error", err.Error()))
			return 1
		}
		return 0
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", slog.String("error", err.Error()))
			return 1
		}

		if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server stopped with error", slog.String("error", err.Error()))
			return 1
		}
		logger.Info("clocktower server stopped cleanly")
		return 0
	}
}

func resolveHealthcheckURL(addr string) string {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		trimmed = config.DefaultAddr
	}
	host, port, err := net.SplitHostPort(trimmed)
	if err == nil && port != "" {
		switch host {
		case "", "0.0.0.0", "::":
			return "http://127.0.0.1:" + port + "/healthz"
		default:
			return "http://" + net.JoinHostPort(host, port) + "/healthz"
		}
	}
	trimmed = strings.TrimPrefix(trimmed, "http://")
	trimmed = strings.TrimRight(trimmed, "/")
	return "http://" + trimmed + "/healthz"
}

func runHealthcheck(ctx context.Context, addr string, client *http.Client) error {
	if client == nil {
		client = &http.Client{Timeout: healthcheckTimeout}
	}
	ctx, cancel := context.WithTimeout(ctx, healthcheckTimeout)
	defer cancel()

	targetURL := resolveHealthcheckURL(addr)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return fmt.Errorf("build healthcheck request: %w", err)
	}

	resp, err := client.Do(req) // #nosec G704 -- local self-healthcheck targeting configured CLOCKTOWER_ADDR
	if err != nil {
		return fmt.Errorf("request %s: %w", targetURL, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("unexpected status %d", resp.StatusCode)
	}

	var payload api.HealthResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64*1024)).Decode(&payload); err != nil {
		return fmt.Errorf("decode healthcheck response: %w", err)
	}
	if payload.Status != api.HealthResponseStatusOk {
		return fmt.Errorf("unexpected health status %q", payload.Status)
	}
	return nil
}
