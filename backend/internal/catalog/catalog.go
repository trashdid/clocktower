package catalog

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/clocktower/clocktower/internal/adapters"
	"github.com/clocktower/clocktower/internal/api"
)

const (
	// SupportedVersion is the only supported services.yaml schema version.
	SupportedVersion = 1
	// DefaultTitle is used when services.yaml omits or leaves title blank.
	DefaultTitle = "Clocktower"
)

// RawConfig represents the top-level YAML structure of services.yaml (version 1).
type RawConfig struct {
	Version int         `yaml:"version"`
	Title   string      `yaml:"title"`
	Groups  []RawGroup  `yaml:"groups"`
	Widgets []RawWidget `yaml:"widgets"`
	Actions []RawAction `yaml:"actions"`
}

// RawGroup represents a service group entry in services.yaml.
type RawGroup struct {
	ID            string       `yaml:"id"`
	Name          string       `yaml:"name"`
	Description   string       `yaml:"description"`
	Icon          string       `yaml:"icon"`
	Collapsed     bool         `yaml:"collapsed"`
	AllowedGroups []string     `yaml:"allowed_groups"`
	Services      []RawService `yaml:"services"`
}

// RawService represents an individual service card entry in services.yaml.
type RawService struct {
	ID            string     `yaml:"id"`
	Name          string     `yaml:"name"`
	Description   string     `yaml:"description"`
	URL           string     `yaml:"url"`
	Icon          string     `yaml:"icon"`
	Container     string     `yaml:"container"`
	AllowedGroups []string   `yaml:"allowed_groups"`
	OpenInNewTab  *bool      `yaml:"open_in_new_tab"`
	Widget        *RawWidget `yaml:"widget"`
}

// Snapshot holds a validated, normalized catalog loaded from services.yaml.
type Snapshot struct {
	Title       string
	Groups      []Group
	Widgets     []Widget
	WidgetsByID map[string]Widget
	Actions     []Action
	ActionsByID map[string]Action
	UpdatedAt   time.Time

	modTime  time.Time
	size     int64
	fileInfo os.FileInfo
}

// Group is a validated, normalized service group.
type Group struct {
	ID            string
	Name          string
	Description   *string
	Icon          *string
	Collapsed     bool
	AllowedGroups []string
	Services      []Service
}

// Service is a validated, normalized service item.
type Service struct {
	ID            string
	Name          string
	Description   string
	URL           string
	Icon          string
	Container     string
	AllowedGroups []string
	OpenInNewTab  bool
	Widget        *Widget
}

// Catalog loads, validates, and caches services.yaml with live mtime/size reload.
type Catalog struct {
	path      string
	logger    *slog.Logger
	lookupEnv EnvLookupFunc

	mu       sync.RWMutex
	snapshot *Snapshot
}

// NewCatalog creates a new Catalog loader for the configured services.yaml path.
func NewCatalog(path string, logger *slog.Logger) *Catalog {
	return NewCatalogWithEnv(path, logger, os.LookupEnv)
}

// NewCatalogWithEnv creates a new Catalog loader using a custom env lookup function.
func NewCatalogWithEnv(path string, logger *slog.Logger, lookupEnv EnvLookupFunc) *Catalog {
	if logger == nil {
		logger = slog.Default()
	}
	if lookupEnv == nil {
		lookupEnv = os.LookupEnv
	}
	return &Catalog{
		path:      strings.TrimSpace(path),
		logger:    logger,
		lookupEnv: lookupEnv,
	}
}

// Get returns the current validated catalog snapshot, reloading if mtime or size changed.
// If reload fails after a valid snapshot was previously loaded, it logs a warning and
// returns the last valid snapshot. If no valid snapshot has ever loaded, it returns an error.
func (c *Catalog) Get(ctx context.Context) (*Snapshot, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
	}
	if c.path == "" {
		return nil, errors.New("services catalog path is empty")
	}

	info, statErr := os.Stat(c.path)
	if statErr == nil && info.Mode().IsRegular() {
		c.mu.RLock()
		snap := c.snapshot
		if snap != nil && os.SameFile(info, snap.fileInfo) && info.ModTime().Equal(snap.modTime) && info.Size() == snap.size {
			c.mu.RUnlock()
			return snap, nil
		}
		c.mu.RUnlock()
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	info, statErr = os.Stat(c.path)
	if statErr != nil {
		return c.fallbackOrError(fmt.Errorf("stat services catalog: %w", statErr))
	}
	if !info.Mode().IsRegular() {
		return c.fallbackOrError(fmt.Errorf("services catalog is not a regular file"))
	}

	if c.snapshot != nil && os.SameFile(info, c.snapshot.fileInfo) && info.ModTime().Equal(c.snapshot.modTime) && info.Size() == c.snapshot.size {
		return c.snapshot, nil
	}

	cleanPath := filepath.Clean(c.path)
	// #nosec G304 -- cleanPath comes from operator-configured CLOCKTOWER_SERVICES_CONFIG_PATH.
	rawBytes, readErr := os.ReadFile(cleanPath)
	if readErr != nil {
		return c.fallbackOrError(fmt.Errorf("read services catalog: %w", readErr))
	}

	snap, parseErr := ParseAndValidateWithEnv(rawBytes, info.ModTime(), info.Size(), c.lookupEnv)
	if parseErr != nil {
		return c.fallbackOrError(parseErr)
	}

	snap.fileInfo = info
	c.snapshot = snap
	return snap, nil
}

func (c *Catalog) fallbackOrError(err error) (*Snapshot, error) {
	if c.snapshot != nil {
		c.logger.Warn("failed to reload services catalog; retaining last valid snapshot",
			"path", c.path,
			"error", err,
		)
		return c.snapshot, nil
	}
	return nil, err
}

// ParseAndValidate parses YAML bytes and validates them against the services.yaml v1 schema.
func ParseAndValidate(data []byte, modTime time.Time, size int64) (*Snapshot, error) {
	return ParseAndValidateWithEnv(data, modTime, size, os.LookupEnv)
}

// ParseAndValidateWithEnv parses YAML bytes and resolves widget ${ENV_VAR} references using lookupEnv.
func ParseAndValidateWithEnv(data []byte, modTime time.Time, size int64, lookupEnv EnvLookupFunc) (*Snapshot, error) {
	var raw RawConfig
	if err := yaml.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("parse services yaml: %w", err)
	}

	if raw.Version != SupportedVersion {
		return nil, fmt.Errorf("unsupported services.yaml version %d (want %d)", raw.Version, SupportedVersion)
	}

	title := strings.TrimSpace(raw.Title)
	if title == "" {
		title = DefaultTitle
	}

	seenGroups := make(map[string]struct{}, len(raw.Groups))
	seenGroupNames := make(map[string]struct{}, len(raw.Groups))
	seenServices := make(map[string]struct{})
	seenWidgets := make(map[string]struct{})
	allWidgets := make([]Widget, 0, len(raw.Widgets))
	widgetsByID := make(map[string]Widget, len(raw.Widgets))

	for wi, rw := range raw.Widgets {
		ctxLabel := fmt.Sprintf("widgets[%d]", wi)
		w, err := validateAndNormalizeWidget(rw, ctxLabel, "", "", nil, nil, seenWidgets, lookupEnv)
		if err != nil {
			return nil, err
		}
		allWidgets = append(allWidgets, w)
		widgetsByID[w.ID] = w
	}

	groups := make([]Group, 0, len(raw.Groups))
	for gi, rg := range raw.Groups {
		gid := strings.TrimSpace(rg.ID)
		if gid == "" {
			return nil, fmt.Errorf("group[%d]: id is required", gi)
		}
		if _, exists := seenGroups[gid]; exists {
			return nil, fmt.Errorf("group[%d]: duplicate group id %q", gi, gid)
		}
		seenGroups[gid] = struct{}{}

		gname := strings.TrimSpace(rg.Name)
		if gname == "" {
			return nil, fmt.Errorf("group %q: name is required", gid)
		}
		if _, exists := seenGroupNames[gname]; exists {
			return nil, fmt.Errorf("group %q: duplicate group name %q", gid, gname)
		}
		seenGroupNames[gname] = struct{}{}

		var descPtr *string
		if desc := strings.TrimSpace(rg.Description); desc != "" {
			descPtr = &desc
		}

		var iconPtr *string
		if icon := strings.TrimSpace(rg.Icon); icon != "" {
			if _, ok := ValidateIconFilename(icon); !ok {
				return nil, fmt.Errorf("group %q: invalid icon filename %q", gid, icon)
			}
			iconPtr = &icon
		}

		groupAllowed := normalizeGroupList(rg.AllowedGroups)
		services := make([]Service, 0, len(rg.Services))
		for si, rs := range rg.Services {
			sid := strings.TrimSpace(rs.ID)
			if sid == "" {
				return nil, fmt.Errorf("group %q service[%d]: id is required", gid, si)
			}
			if _, exists := seenServices[sid]; exists {
				return nil, fmt.Errorf("group %q service %q: duplicate service id across catalog", gid, sid)
			}
			seenServices[sid] = struct{}{}

			sname := strings.TrimSpace(rs.Name)
			if sname == "" {
				return nil, fmt.Errorf("service %q: name is required", sid)
			}

			sdesc := strings.TrimSpace(rs.Description)
			if sdesc == "" {
				return nil, fmt.Errorf("service %q: description is required", sid)
			}

			surl := strings.TrimSpace(rs.URL)
			if !isValidHTTPURL(surl) {
				return nil, fmt.Errorf("service %q: invalid http/https url %q", sid, surl)
			}

			sicon := strings.TrimSpace(rs.Icon)
			if _, ok := ValidateIconFilename(sicon); !ok {
				return nil, fmt.Errorf("service %q: invalid or missing icon filename %q", sid, sicon)
			}

			openInNewTab := true
			if rs.OpenInNewTab != nil {
				openInNewTab = *rs.OpenInNewTab
			}

			svcAllowed := normalizeGroupList(rs.AllowedGroups)
			var svcWidget *Widget
			if rs.Widget != nil {
				ctxLabel := fmt.Sprintf("group %q service %q widget", gid, sid)
				w, err := validateAndNormalizeWidget(*rs.Widget, ctxLabel, sid, sname, groupAllowed, svcAllowed, seenWidgets, lookupEnv)
				if err != nil {
					return nil, err
				}
				wCopy := w
				svcWidget = &wCopy
				allWidgets = append(allWidgets, w)
				widgetsByID[w.ID] = w
			}

			services = append(services, Service{
				ID:            sid,
				Name:          sname,
				Description:   sdesc,
				URL:           surl,
				Icon:          sicon,
				Container:     strings.TrimSpace(rs.Container),
				AllowedGroups: svcAllowed,
				OpenInNewTab:  openInNewTab,
				Widget:        svcWidget,
			})
		}

		groups = append(groups, Group{
			ID:            gid,
			Name:          gname,
			Description:   descPtr,
			Icon:          iconPtr,
			Collapsed:     rg.Collapsed,
			AllowedGroups: groupAllowed,
			Services:      services,
		})
	}

	actions, actionsByID, err := validateActions(raw.Actions)
	if err != nil {
		return nil, err
	}

	return &Snapshot{
		Title:       title,
		Groups:      groups,
		Widgets:     allWidgets,
		WidgetsByID: widgetsByID,
		Actions:     actions,
		ActionsByID: actionsByID,
		UpdatedAt:   time.Now().UTC(),
		modTime:     modTime,
		size:        size,
	}, nil
}

// FilterForUser filters a catalog snapshot using server-side RBAC rules and populates
// container health status for each visible service.
func FilterForUser(
	snap *Snapshot,
	groups []string,
	isAdmin bool,
	ctx context.Context,
	health adapters.ContainerHealthProvider,
) api.ServicesResponse {
	if snap == nil {
		return api.ServicesResponse{
			Title:     DefaultTitle,
			Groups:    []api.ServiceGroup{},
			UpdatedAt: time.Now().UTC(),
		}
	}

	userGroupSet := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		trimmed := strings.TrimSpace(g)
		if trimmed != "" {
			userGroupSet[trimmed] = struct{}{}
		}
	}

	visibleGroups := make([]api.ServiceGroup, 0, len(snap.Groups))
	for _, g := range snap.Groups {
		if !isAllowed(userGroupSet, g.AllowedGroups, isAdmin) {
			continue
		}

		visibleServices := make([]api.ServiceItem, 0, len(g.Services))
		for _, s := range g.Services {
			if !isAllowed(userGroupSet, s.AllowedGroups, isAdmin) {
				continue
			}

			var containerPtr *string
			containerStatus := api.ContainerStatusNone
			if s.Container != "" {
				cName := s.Container
				containerPtr = &cName
				if health != nil {
					containerStatus = health.StatusFor(ctx, cName)
				} else {
					containerStatus = api.ContainerStatusUnknown
				}
			}

			var widgetIDPtr *string
			if s.Widget != nil && s.Widget.IsVisibleTo(groups, isAdmin) {
				wid := s.Widget.ID
				widgetIDPtr = &wid
			}

			visibleServices = append(visibleServices, api.ServiceItem{
				Id:              s.ID,
				Name:            s.Name,
				Description:     s.Description,
				Url:             s.URL,
				Icon:            s.Icon,
				Container:       containerPtr,
				ContainerStatus: containerStatus,
				OpenInNewTab:    s.OpenInNewTab,
				WidgetId:        widgetIDPtr,
			})
		}

		if len(visibleServices) == 0 {
			continue
		}

		visibleGroups = append(visibleGroups, api.ServiceGroup{
			Id:          g.ID,
			Name:        g.Name,
			Description: copyStringPtr(g.Description),
			Icon:        copyStringPtr(g.Icon),
			Collapsed:   g.Collapsed,
			Services:    visibleServices,
		})
	}

	return api.ServicesResponse{
		Title:     snap.Title,
		Groups:    visibleGroups,
		UpdatedAt: snap.UpdatedAt,
	}
}

func isAllowed(userGroups map[string]struct{}, allowedGroups []string, isAdmin bool) bool {
	if isAdmin || len(allowedGroups) == 0 {
		return true
	}
	for _, required := range allowedGroups {
		if _, ok := userGroups[required]; ok {
			return true
		}
	}
	return false
}

func normalizeGroupList(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, g := range raw {
		trimmed := strings.TrimSpace(g)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func isValidHTTPURL(raw string) bool {
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

func copyStringPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
