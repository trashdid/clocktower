package server

import (
	"log/slog"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
	"github.com/clocktower/clocktower/internal/auth"
	"github.com/clocktower/clocktower/internal/catalog"
	"github.com/clocktower/clocktower/internal/config"
	"github.com/clocktower/clocktower/internal/prefs"
	"github.com/clocktower/clocktower/internal/webui"
	"github.com/clocktower/clocktower/internal/widgets"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// Dependencies groups all collaborators required by the HTTP router and handlers.
type Dependencies struct {
	Config          config.Config
	Logger          *slog.Logger
	Auth            auth.Authenticator
	Catalog         *catalog.Catalog
	Icons           *catalog.IconHandler
	CustomCSS       *catalog.CustomCSSHandler
	ContainerHealth adapters.ContainerHealthProvider
	Telemetry       adapters.TelemetryProvider
	Weather         adapters.WeatherProvider
	MediaHighlights adapters.MediaHighlightsAdapter
	Security        adapters.SecurityAdapter
	Backup          adapters.BackupAdapter
	Updates         adapters.UpdatesAdapter
	AdminActions    adapters.AdminActionsAdapter
	Prefs           *prefs.Store
	Widgets         *widgets.Engine
	WebUI           http.Handler
	Now             func() time.Time
}

// NewRouter constructs the complete Clocktower HTTP handler with pluggable
// authentication, OpenAPI routing, fail-closed RBAC middleware, 405/404 API
// isolation, icon/CSS asset serving, and embedded WebUI SPA fallback.
func NewRouter(deps Dependencies) http.Handler {
	deps = withDefaults(deps)
	handler := NewHandler(deps)

	r := chi.NewRouter()
	r.Use(middleware.GetHead)

	if deps.Auth != nil {
		deps.Auth.RegisterRoutes(r)
	}

	requireAuth := auth.RequireAuth(deps.Auth)
	requireAdmin := auth.RequireAdmin()
	requireTelemetry := auth.RequireTelemetry()

	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		methodNotAllowed := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			auth.WriteError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
		})

		if isAPIPath(req.URL.Path) {
			var h http.Handler = methodNotAllowed
			if isAdminAPIPath(req.URL.Path) {
				h = requireAdmin(h)
			} else if isTelemetryAPIPath(req.URL.Path) {
				h = requireTelemetry(h)
			}
			requireAuth(h).ServeHTTP(w, req)
			return
		}

		methodNotAllowed.ServeHTTP(w, req)
	})

	api.HandlerWithOptions(handler, api.ChiServerOptions{
		BaseRouter: r,
		Middlewares: []api.MiddlewareFunc{
			auth.OpenAPISecurityMiddleware(deps.Auth),
		},
		ErrorHandlerFunc: func(w http.ResponseWriter, req *http.Request, err error) {
			// oapi-codegen binds query/path params before running HandlerMiddlewares;
			// fail closed with 401 on protected API routes when unauthenticated.
			if isAPIPath(req.URL.Path) {
				if deps.Auth == nil {
					auth.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
					return
				}
				if _, authErr := deps.Auth.Authenticate(req.Context(), req); authErr != nil {
					auth.WriteError(w, http.StatusUnauthorized, "unauthorized", "Authentication required")
					return
				}
			}
			auth.WriteError(w, http.StatusBadRequest, "bad_request", err.Error())
		},
	})

	apiNotFoundHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		auth.WriteError(w, http.StatusNotFound, "not_found", "API endpoint not found")
	})
	adminNotFound := requireAuth(requireAdmin(apiNotFoundHandler))
	apiNotFound := requireAuth(apiNotFoundHandler)

	// Handle unmatched /api/*, /api/v1/admin/*, /auth/*, and /icons* inside NotFound
	// so we never shadow MethodNotAllowed on registered routes and never leak SPA HTML
	// for invalid API, auth, or icon paths.
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		if isAdminAPIPath(req.URL.Path) {
			adminNotFound.ServeHTTP(w, req)
			return
		}
		if isAPIPath(req.URL.Path) {
			apiNotFound.ServeHTTP(w, req)
			return
		}

		collapsed := collapseSlashes("/" + req.URL.Path)
		if collapsed == "/icons" || collapsed == "/icons/" {
			auth.WriteError(w, http.StatusNotFound, "icon_not_found", "Icon not found")
			return
		}
		if strings.HasPrefix(collapsed, "/icons/") {
			auth.WriteError(w, http.StatusBadRequest, "invalid_icon_filename", "Invalid icon filename")
			return
		}
		if collapsed == "/auth" || strings.HasPrefix(collapsed, "/auth/") {
			auth.WriteError(w, http.StatusNotFound, "not_found", "Auth endpoint not found")
			return
		}
		if collapsed == "/healthz" || collapsed == "/custom.css" {
			auth.WriteError(w, http.StatusNotFound, "not_found", "Endpoint not found")
			return
		}

		deps.WebUI.ServeHTTP(w, req)
	})

	return r
}

func isAPIPath(rawPath string) bool {
	collapsed := collapseSlashes("/" + rawPath)
	clean := path.Clean(collapsed)
	return collapsed == "/api" || strings.HasPrefix(collapsed, "/api/") ||
		clean == "/api" || strings.HasPrefix(clean, "/api/")
}

func isAdminAPIPath(rawPath string) bool {
	collapsed := collapseSlashes("/" + rawPath)
	clean := path.Clean(collapsed)
	return collapsed == "/api/v1/admin" || strings.HasPrefix(collapsed, "/api/v1/admin/") ||
		clean == "/api/v1/admin" || strings.HasPrefix(clean, "/api/v1/admin/")
}

func isTelemetryAPIPath(rawPath string) bool {
	collapsed := collapseSlashes("/" + rawPath)
	clean := path.Clean(collapsed)
	return collapsed == "/api/v1/telemetry" || clean == "/api/v1/telemetry"
}

func collapseSlashes(p string) string {
	for strings.Contains(p, "//") {
		p = strings.ReplaceAll(p, "//", "/")
	}
	return p
}

func withDefaults(deps Dependencies) Dependencies {
	if deps.Logger == nil {
		deps.Logger = slog.Default()
	}
	if deps.Auth == nil {
		authenticator, err := auth.NewAuthenticator(deps.Config, auth.WithLogger(deps.Logger))
		if err != nil {
			deps.Logger.Error("failed to initialize default authenticator; API routes will fail closed", slog.String("error", err.Error()))
		} else {
			deps.Auth = authenticator
		}
	}
	if deps.Catalog == nil {
		deps.Catalog = catalog.NewCatalog(deps.Config.ServicesConfigPath, deps.Logger)
	}
	if deps.Icons == nil {
		deps.Icons = catalog.NewIconHandler(deps.Config.IconsDir, deps.Logger)
	}
	if deps.CustomCSS == nil {
		deps.CustomCSS = catalog.NewCustomCSSHandler(deps.Config.CustomCSSPath, deps.Logger)
	}
	if deps.ContainerHealth == nil {
		deps.ContainerHealth = adapters.StubContainerHealthProvider{}
	}
	if deps.Telemetry == nil {
		deps.Telemetry = adapters.StubTelemetryProvider{}
	}
	if deps.Weather == nil {
		deps.Weather = adapters.StubWeatherProvider{LocationName: deps.Config.WeatherLocationName}
	}
	if deps.MediaHighlights == nil {
		deps.MediaHighlights = adapters.StubMediaHighlightsAdapter{}
	}
	if deps.Security == nil {
		deps.Security = adapters.StubSecurityAdapter{}
	}
	if deps.Backup == nil {
		deps.Backup = adapters.StubBackupAdapter{}
	}
	if deps.Updates == nil {
		deps.Updates = adapters.StubUpdatesAdapter{}
	}
	if deps.AdminActions == nil {
		deps.AdminActions = adapters.StubAdminActionsAdapter{}
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.Prefs == nil {
		deps.Prefs = prefs.NewStore(prefs.Options{
			Dir:    deps.Config.PrefsDir,
			Logger: deps.Logger,
			Now:    deps.Now,
		})
	}
	if deps.Widgets == nil {
		eng, err := widgets.NewEngine(widgets.Options{
			WidgetsDir:        deps.Config.WidgetsDir,
			DefaultStaleAfter: deps.Config.WidgetDefaultStaleAfter,
			DefaultTTL:        deps.Config.WidgetDefaultTTL,
			HTTPTimeout:       deps.Config.WidgetHTTPTimeout,
			MaxBodyBytes:      deps.Config.WidgetMaxBodyBytes,
			MediaMaxBytes:     deps.Config.WidgetMediaMaxBytes,
			MediaCacheBytes:   deps.Config.WidgetMediaCacheBytes,
			MediaRefSecret:    deps.Config.OIDCSessionSecret,
			Logger:            deps.Logger,
			Now:               deps.Now,
		})
		if err != nil {
			deps.Logger.Error("failed to initialize default widget engine", slog.String("error", err.Error()))
		} else {
			deps.Widgets = eng
		}
	}
	if deps.WebUI == nil {
		deps.WebUI = webui.NewHandler()
	}
	return deps
}
