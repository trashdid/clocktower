package catalog

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/clocktower/clocktower/internal/api"
)

const (
	// MaxWidgetIDLen bounds safe widget IDs.
	MaxWidgetIDLen = 128
	// DefaultWidgetItemLimit is the default item cap for HTTP list/media-row widgets.
	DefaultWidgetItemLimit = 20
	// MaxWidgetItemLimit is the maximum allowed item cap for HTTP list/media-row widgets.
	MaxWidgetItemLimit = 100
	// ToneWarningIfGt0 resolves dynamically to warn when numeric > 0 else ok.
	ToneWarningIfGt0 = "warning-if-gt-0"
	// UnconfiguredWidgetReason is a safe, secret-free diagnostic shown when ${ENV_VAR} is missing.
	UnconfiguredWidgetReason = "widget environment configuration is incomplete"
)

var (
	widgetIDPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	envVarPattern   = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)
)

// EnvLookupFunc resolves an environment variable value (matching os.LookupEnv).
type EnvLookupFunc func(string) (string, bool)

// RawWidget represents a widget definition in services.yaml (top-level or service.widget).
type RawWidget struct {
	ID            string               `yaml:"id"`
	Title         string               `yaml:"title"`
	Type          string               `yaml:"type"`
	Template      string               `yaml:"template"`
	Placement     string               `yaml:"placement"`
	PerUser       bool                 `yaml:"per_user"`
	StaleAfter    string               `yaml:"stale_after"`
	TTL           string               `yaml:"ttl"`
	AllowedGroups []string             `yaml:"allowed_groups"`
	AdminOnly     bool                 `yaml:"admin_only"`
	Sensitive     bool                 `yaml:"sensitive"`
	HTTP          *RawWidgetHTTP       `yaml:"http"`
	MediaProxy    *RawWidgetMediaProxy `yaml:"media_proxy"`
}

// RawWidgetHTTP represents declarative HTTP proxy settings for type: http widgets.
type RawWidgetHTTP struct {
	URL     string               `yaml:"url"`
	Headers map[string]string    `yaml:"headers"`
	Fields  []RawWidgetHTTPField `yaml:"fields"`
	Items   *RawWidgetHTTPItems  `yaml:"items"`
}

// RawWidgetHTTPField defines a single JSONPath/gjson extracted metric.
type RawWidgetHTTPField struct {
	ID       string `yaml:"id"`
	Label    string `yaml:"label"`
	Path     string `yaml:"path"`
	Format   string `yaml:"format"`
	Currency string `yaml:"currency"`
	Unit     string `yaml:"unit"`
	Tone     string `yaml:"tone"`
	URL      string `yaml:"url"`
}

// RawWidgetHTTPItems defines array extraction for list/media-row HTTP widgets.
type RawWidgetHTTPItems struct {
	Path            string `yaml:"path"`
	ID              string `yaml:"id"`
	Title           string `yaml:"title"`
	Subtitle        string `yaml:"subtitle"`
	Meta            string `yaml:"meta"`
	URL             string `yaml:"url"`
	ImageURL        string `yaml:"image_url"`
	ProgressPercent string `yaml:"progress_percent"`
	Tone            string `yaml:"tone"`
	Limit           int    `yaml:"limit"`
}

// RawWidgetMediaProxy configures origin allowlisting for proxied widget thumbnails.
type RawWidgetMediaProxy struct {
	AllowedOrigins []string          `yaml:"allowed_origins"`
	Headers        map[string]string `yaml:"headers"`
}

// Widget is a validated, normalized widget configuration.
type Widget struct {
	ID                         string
	Title                      string
	Type                       api.WidgetType
	Template                   api.WidgetTemplate
	Placement                  api.WidgetPlacement
	ServiceID                  string
	PerUser                    bool
	StaleAfter                 time.Duration
	TTL                        time.Duration
	AllowedGroups              []string
	ParentGroupAllowedGroups   []string
	ParentServiceAllowedGroups []string
	AdminOnly                  bool
	Sensitive                  bool
	Unconfigured               bool
	UnconfiguredReason         string
	HTTP                       *WidgetHTTPConfig
	MediaProxy                 *WidgetMediaProxyConfig
	ConfigFingerprint          string
}

// WidgetHTTPConfig holds resolved HTTP widget settings. Its LogValue redacts URL and header values.
type WidgetHTTPConfig struct {
	URL     string
	Headers map[string]string
	Fields  []WidgetHTTPField
	Items   *WidgetHTTPItems
}

// WidgetHTTPField is a validated HTTP field extraction rule.
type WidgetHTTPField struct {
	ID       string
	Label    string
	Path     string
	Format   string
	Currency string
	Unit     string
	Tone     string
	URL      string
}

// WidgetHTTPItems is a validated HTTP array item extraction rule.
type WidgetHTTPItems struct {
	Path            string
	ID              string
	Title           string
	Subtitle        string
	Meta            string
	URL             string
	ImageURL        string
	ProgressPercent string
	Tone            string
	Limit           int
}

// WidgetMediaProxyConfig holds normalized media proxy origin allowlists and optional headers.
type WidgetMediaProxyConfig struct {
	AllowedOrigins []string
	Headers        map[string]string
}

// LogValue redacts secrets when a Widget is logged via slog.
func (w Widget) LogValue() slog.Value {
	return slog.GroupValue(
		slog.String("id", w.ID),
		slog.String("type", string(w.Type)),
		slog.String("template", string(w.Template)),
		slog.String("placement", string(w.Placement)),
		slog.String("service_id", w.ServiceID),
		slog.Bool("per_user", w.PerUser),
		slog.Bool("admin_only", w.AdminOnly),
		slog.Bool("sensitive", w.Sensitive),
		slog.Bool("unconfigured", w.Unconfigured),
	)
}

// LogValue redacts resolved HTTP URL and header values when logged via slog.
func (h WidgetHTTPConfig) LogValue() slog.Value {
	keys := make([]string, 0, len(h.Headers))
	for k := range h.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return slog.GroupValue(
		slog.String("url", "<redacted>"),
		slog.Any("header_keys", keys),
		slog.Int("fields_count", len(h.Fields)),
		slog.Bool("has_items", h.Items != nil),
	)
}

// LogValue redacts optional media proxy header values when logged via slog.
func (m WidgetMediaProxyConfig) LogValue() slog.Value {
	keys := make([]string, 0, len(m.Headers))
	for k := range m.Headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return slog.GroupValue(
		slog.Any("allowed_origins", m.AllowedOrigins),
		slog.Any("header_keys", keys),
	)
}

// ValidateWidgetID enforces safe single-segment widget identifiers.
func ValidateWidgetID(id string) bool {
	if len(id) < 1 || len(id) > MaxWidgetIDLen {
		return false
	}
	if id == "." || id == ".." || strings.Contains(id, "..") {
		return false
	}
	if strings.ContainsAny(id, "/\\\x00") {
		return false
	}
	return widgetIDPattern.MatchString(id)
}

// IsVisibleTo enforces server-side widget RBAC, including the stricter intersection
// of parent group, parent service, and widget allowed_groups for service.widget entries.
func (w Widget) IsVisibleTo(groups []string, isAdmin bool) bool {
	if w.AdminOnly {
		return isAdmin
	}
	if isAdmin {
		return true
	}
	userGroupSet := make(map[string]struct{}, len(groups))
	for _, g := range groups {
		trimmed := strings.TrimSpace(g)
		if trimmed != "" {
			userGroupSet[trimmed] = struct{}{}
		}
	}
	return isAllowed(userGroupSet, w.ParentGroupAllowedGroups, false) &&
		isAllowed(userGroupSet, w.ParentServiceAllowedGroups, false) &&
		isAllowed(userGroupSet, w.AllowedGroups, false)
}

// AllowsMediaOrigin reports whether rawURL's scheme://host origin is allowlisted by w.MediaProxy.
func (w Widget) AllowsMediaOrigin(rawURL string) bool {
	if w.MediaProxy == nil || len(w.MediaProxy.AllowedOrigins) == 0 {
		return false
	}
	origin, ok := NormalizeOrigin(rawURL)
	if !ok {
		return false
	}
	for _, allowed := range w.MediaProxy.AllowedOrigins {
		if origin == allowed {
			return true
		}
	}
	return false
}

// NormalizeOrigin extracts lowercase "scheme://host" from an http/https URL.
func NormalizeOrigin(raw string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Host == "" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(u.Host), true
}

func validateAndNormalizeWidget(
	raw RawWidget,
	ctxLabel string,
	serviceID string,
	defaultTitle string,
	parentGroupAllowed []string,
	parentServiceAllowed []string,
	seenWidgets map[string]struct{},
	lookupEnv EnvLookupFunc,
) (Widget, error) {
	id := strings.TrimSpace(raw.ID)
	if id == "" && serviceID != "" {
		id = "service-" + serviceID
	}
	if !ValidateWidgetID(id) {
		return Widget{}, fmt.Errorf("%s: invalid widget id %q", ctxLabel, id)
	}
	if _, exists := seenWidgets[id]; exists {
		return Widget{}, fmt.Errorf("%s: duplicate widget id %q across catalog", ctxLabel, id)
	}
	seenWidgets[id] = struct{}{}

	title := strings.TrimSpace(raw.Title)
	if title == "" {
		if serviceID != "" && defaultTitle != "" {
			title = defaultTitle
		} else {
			return Widget{}, fmt.Errorf("widget %q: title is required", id)
		}
	}

	wType := api.WidgetType(strings.ToLower(strings.TrimSpace(raw.Type)))
	switch wType {
	case api.WidgetType("file"), api.WidgetType("http"):
	default:
		return Widget{}, fmt.Errorf("widget %q: invalid type %q (want file or http)", id, raw.Type)
	}

	tmplRaw := strings.ToLower(strings.TrimSpace(raw.Template))
	if tmplRaw == "" && serviceID != "" {
		tmplRaw = "stat-badges"
	}
	wTemplate := api.WidgetTemplate(tmplRaw)
	switch wTemplate {
	case api.WidgetTemplate("stat-badges"),
		api.WidgetTemplate("progress"),
		api.WidgetTemplate("kv"),
		api.WidgetTemplate("list"),
		api.WidgetTemplate("media-row"):
	default:
		return Widget{}, fmt.Errorf("widget %q: invalid template %q", id, raw.Template)
	}

	var wPlacement api.WidgetPlacement
	rawPlacement := strings.ToLower(strings.TrimSpace(raw.Placement))
	if serviceID != "" {
		if rawPlacement != "" && rawPlacement != "service-card" {
			return Widget{}, fmt.Errorf("widget %q: service.widget placement must be service-card (got %q)", id, raw.Placement)
		}
		wPlacement = api.WidgetPlacement("service-card")
	} else {
		switch api.WidgetPlacement(rawPlacement) {
		case api.WidgetPlacement("sidebar"),
			api.WidgetPlacement("top"),
			api.WidgetPlacement("above-groups"),
			api.WidgetPlacement("below-groups"):
			wPlacement = api.WidgetPlacement(rawPlacement)
		default:
			return Widget{}, fmt.Errorf("widget %q: invalid placement %q (want sidebar, top, above-groups, or below-groups)", id, raw.Placement)
		}
	}

	if raw.PerUser && wType != api.WidgetType("file") {
		return Widget{}, fmt.Errorf("widget %q: per_user is only supported for type file", id)
	}

	var staleAfter time.Duration
	if s := strings.TrimSpace(raw.StaleAfter); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return Widget{}, fmt.Errorf("widget %q: invalid stale_after duration %q", id, s)
		}
		staleAfter = d
	}

	var ttl time.Duration
	if s := strings.TrimSpace(raw.TTL); s != "" {
		d, err := time.ParseDuration(s)
		if err != nil || d <= 0 {
			return Widget{}, fmt.Errorf("widget %q: invalid ttl duration %q", id, s)
		}
		ttl = d
	}

	w := Widget{
		ID:                         id,
		Title:                      title,
		Type:                       wType,
		Template:                   wTemplate,
		Placement:                  wPlacement,
		ServiceID:                  serviceID,
		PerUser:                    raw.PerUser,
		StaleAfter:                 staleAfter,
		TTL:                        ttl,
		AllowedGroups:              normalizeGroupList(raw.AllowedGroups),
		ParentGroupAllowedGroups:   normalizeGroupList(parentGroupAllowed),
		ParentServiceAllowedGroups: normalizeGroupList(parentServiceAllowed),
		AdminOnly:                  raw.AdminOnly,
		Sensitive:                  raw.Sensitive,
	}

	if wType == api.WidgetType("file") {
		if raw.HTTP != nil {
			return Widget{}, fmt.Errorf("widget %q: http configuration is not allowed for type file", id)
		}
	} else {
		if raw.HTTP == nil {
			return Widget{}, fmt.Errorf("widget %q: http configuration is required for type http", id)
		}
		httpCfg, unconfigured, err := validateAndResolveWidgetHTTP(id, raw.HTTP, lookupEnv)
		if err != nil {
			return Widget{}, err
		}
		if unconfigured {
			w.Unconfigured = true
			w.UnconfiguredReason = UnconfiguredWidgetReason
		} else {
			w.HTTP = httpCfg
		}
	}

	if raw.MediaProxy != nil {
		mpCfg, err := validateAndResolveMediaProxy(id, raw.MediaProxy, lookupEnv)
		if err != nil {
			return Widget{}, err
		}
		w.MediaProxy = mpCfg
	}

	w.ConfigFingerprint = computeWidgetFingerprint(w)
	return w, nil
}

func validateAndResolveWidgetHTTP(widgetID string, raw *RawWidgetHTTP, lookupEnv EnvLookupFunc) (*WidgetHTTPConfig, bool, error) {
	rawURL := strings.TrimSpace(raw.URL)
	if rawURL == "" {
		return nil, false, fmt.Errorf("widget %q: http.url is required", widgetID)
	}

	hasEnvInURL := envVarPattern.MatchString(rawURL)
	if !hasEnvInURL && !isValidHTTPURL(rawURL) {
		return nil, false, fmt.Errorf("widget %q: invalid http.url (must be http/https)", widgetID)
	}

	if len(raw.Fields) == 0 && raw.Items == nil {
		return nil, false, fmt.Errorf("widget %q: http widget requires at least one field or items mapping", widgetID)
	}

	fields := make([]WidgetHTTPField, 0, len(raw.Fields))
	for fi, rf := range raw.Fields {
		label := strings.TrimSpace(rf.Label)
		path := strings.TrimSpace(rf.Path)
		if label == "" {
			return nil, false, fmt.Errorf("widget %q: http.fields[%d].label is required", widgetID, fi)
		}
		if path == "" {
			return nil, false, fmt.Errorf("widget %q: http.fields[%d].path is required", widgetID, fi)
		}
		format := strings.ToLower(strings.TrimSpace(rf.Format))
		if format != "" && !isValidWidgetFormat(format) {
			return nil, false, fmt.Errorf("widget %q: http.fields[%d] has invalid format %q", widgetID, fi, rf.Format)
		}
		tone := strings.ToLower(strings.TrimSpace(rf.Tone))
		if tone != "" && !isValidWidgetTone(tone, true) {
			return nil, false, fmt.Errorf("widget %q: http.fields[%d] has invalid tone %q", widgetID, fi, rf.Tone)
		}
		linkURL := strings.TrimSpace(rf.URL)
		if linkURL != "" && !isValidHTTPURL(linkURL) {
			return nil, false, fmt.Errorf("widget %q: http.fields[%d] has invalid url", widgetID, fi)
		}
		fields = append(fields, WidgetHTTPField{
			ID:       strings.TrimSpace(rf.ID),
			Label:    label,
			Path:     path,
			Format:   format,
			Currency: strings.TrimSpace(rf.Currency),
			Unit:     strings.TrimSpace(rf.Unit),
			Tone:     tone,
			URL:      linkURL,
		})
	}

	var items *WidgetHTTPItems
	if raw.Items != nil {
		iPath := strings.TrimSpace(raw.Items.Path)
		iTitle := strings.TrimSpace(raw.Items.Title)
		if iPath == "" {
			return nil, false, fmt.Errorf("widget %q: http.items.path is required", widgetID)
		}
		if iTitle == "" {
			return nil, false, fmt.Errorf("widget %q: http.items.title is required", widgetID)
		}
		limit := raw.Items.Limit
		if limit == 0 {
			limit = DefaultWidgetItemLimit
		}
		if limit < 0 || limit > MaxWidgetItemLimit {
			return nil, false, fmt.Errorf("widget %q: http.items.limit must be between 1 and %d", widgetID, MaxWidgetItemLimit)
		}
		items = &WidgetHTTPItems{
			Path:            iPath,
			ID:              strings.TrimSpace(raw.Items.ID),
			Title:           iTitle,
			Subtitle:        strings.TrimSpace(raw.Items.Subtitle),
			Meta:            strings.TrimSpace(raw.Items.Meta),
			URL:             strings.TrimSpace(raw.Items.URL),
			ImageURL:        strings.TrimSpace(raw.Items.ImageURL),
			ProgressPercent: strings.TrimSpace(raw.Items.ProgressPercent),
			Tone:            strings.TrimSpace(raw.Items.Tone),
			Limit:           limit,
		}
	}

	resolvedURL, urlOK := interpolateEnv(rawURL, lookupEnv)
	if !urlOK {
		return nil, true, nil
	}
	if !isValidHTTPURL(resolvedURL) {
		// Expanded env URL invalid — mark unconfigured without logging expanded secret URL.
		return nil, true, nil
	}

	headers := make(map[string]string, len(raw.Headers))
	for k, v := range raw.Headers {
		hk := strings.TrimSpace(k)
		if hk == "" {
			continue
		}
		resolvedVal, ok := interpolateEnv(v, lookupEnv)
		if !ok {
			return nil, true, nil
		}
		headers[hk] = resolvedVal
	}

	return &WidgetHTTPConfig{
		URL:     resolvedURL,
		Headers: headers,
		Fields:  fields,
		Items:   items,
	}, false, nil
}

func validateAndResolveMediaProxy(widgetID string, raw *RawWidgetMediaProxy, lookupEnv EnvLookupFunc) (*WidgetMediaProxyConfig, error) {
	origins := make([]string, 0, len(raw.AllowedOrigins))
	seen := make(map[string]struct{}, len(raw.AllowedOrigins))

	for _, entry := range raw.AllowedOrigins {
		trimmed := strings.TrimSpace(entry)
		if trimmed == "" {
			continue
		}
		if envVarPattern.MatchString(trimmed) {
			resolved, ok := interpolateEnv(trimmed, lookupEnv)
			if !ok {
				// Omit origin cleanly when its ${ENV_VAR} is unset without breaking reload.
				continue
			}
			origin, valid := NormalizeOrigin(resolved)
			if !valid {
				continue
			}
			if _, dup := seen[origin]; !dup {
				seen[origin] = struct{}{}
				origins = append(origins, origin)
			}
			continue
		}
		origin, valid := NormalizeOrigin(trimmed)
		if !valid {
			return nil, fmt.Errorf("widget %q: invalid media_proxy.allowed_origins entry %q", widgetID, trimmed)
		}
		if _, dup := seen[origin]; !dup {
			seen[origin] = struct{}{}
			origins = append(origins, origin)
		}
	}

	headers := make(map[string]string, len(raw.Headers))
	for k, v := range raw.Headers {
		hk := strings.TrimSpace(k)
		if hk == "" {
			continue
		}
		resolvedVal, ok := interpolateEnv(v, lookupEnv)
		if !ok {
			// Skip header resolution gracefully if optional media_proxy env var is missing.
			headers = nil
			break
		}
		headers[hk] = resolvedVal
	}

	return &WidgetMediaProxyConfig{
		AllowedOrigins: origins,
		Headers:        headers,
	}, nil
}

func interpolateEnv(input string, lookup EnvLookupFunc) (string, bool) {
	if lookup == nil {
		return input, !envVarPattern.MatchString(input)
	}
	missing := false
	resolved := envVarPattern.ReplaceAllStringFunc(input, func(match string) string {
		sub := envVarPattern.FindStringSubmatch(match)
		if len(sub) != 2 {
			missing = true
			return ""
		}
		val, ok := lookup(sub[1])
		if !ok || strings.TrimSpace(val) == "" {
			missing = true
			return ""
		}
		return strings.TrimSpace(val)
	})
	if missing {
		return "", false
	}
	return resolved, true
}

func isValidWidgetFormat(f string) bool {
	switch f {
	case "number", "bytes", "currency", "percent", "duration", "text":
		return true
	default:
		return false
	}
}

func isValidWidgetTone(t string, allowDynamic bool) bool {
	switch t {
	case "neutral", "ok", "warn", "error":
		return true
	case ToneWarningIfGt0:
		return allowDynamic
	default:
		return false
	}
}

func computeWidgetFingerprint(w Widget) string {
	type fpPayload struct {
		ID           string
		Type         api.WidgetType
		Template     api.WidgetTemplate
		Placement    api.WidgetPlacement
		PerUser      bool
		Sensitive    bool
		Unconfigured bool
		StaleAfter   time.Duration
		TTL          time.Duration
		HTTP         *WidgetHTTPConfig
		MediaProxy   *WidgetMediaProxyConfig
	}
	p := fpPayload{
		ID:           w.ID,
		Type:         w.Type,
		Template:     w.Template,
		Placement:    w.Placement,
		PerUser:      w.PerUser,
		Sensitive:    w.Sensitive,
		Unconfigured: w.Unconfigured,
		StaleAfter:   w.StaleAfter,
		TTL:          w.TTL,
		HTTP:         w.HTTP,
		MediaProxy:   w.MediaProxy,
	}
	raw, _ := json.Marshal(p)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
