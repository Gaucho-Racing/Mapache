package api

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/database"
	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/admin/web"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gin-gonic/gin"
)

type navItem struct {
	Key, Label, Path string
}

var nav = []navItem{
	{"overview", "Overview", "/"},
	{"admins", "Admins", "/admins"},
	{"can", "CAN Databases", "/can-databases"},
	{"databases", "Databases", "/databases"},
	{"devices", "Devices", "/devices"},
	{"entities", "Entities", "/entities"},
	{"events", "Events", "/events"},
	{"flags", "Feature flags", "/flags"},
	{"ingest", "Ingest", "/ingest"},
	{"jobs", "Jobs", "/jobs"},
	{"orgs", "Organizations", "/orgs"},
	{"rate-limits", "Rate limits", "/rate-limits"},
	{"sessions", "Sessions", "/sessions"},
	{"tokens", "Tokens", "/tokens"},
	{"vehicles", "Vehicles", "/vehicles"},
	{"videos", "Videos", "/videos"},
}

func navItems() []navItem {
	if simulatorEnabled() {
		return append(nav[:len(nav):len(nav)], navItem{"simulator", "Simulator", "/simulator"})
	}
	return nav
}

var assetVersion = func() string {
	if info := buildinfo.Get(); info.Commit != "unknown" {
		return info.CommitShort
	}
	return strconv.FormatInt(time.Now().Unix(), 36)
}()

// asset versions static URLs per build, since the CDN in front of admin
// caches them for hours.
func asset(name string) string {
	return config.BasePath + "/static/" + name + "?v=" + assetVersion
}

func link(path string) string {
	return config.BasePath + path
}

// pages maps a page name to the layout, partials and that page parsed
// together, since every page defines its own "content" template.
var pages map[string]*template.Template

func loadTemplates() {
	funcs := template.FuncMap{
		"navItems": navItems,
		"base":     func() string { return config.BasePath },
		"asset":    asset,
		"build":    currentBuild,
		"ts":       formatTime,
		"ago":      ago,
		"cell":     formatCell,
		"dict":     dict,
		"bytes":    formatBytes,
		"num":      formatNumber,
	}
	files, err := fs.Glob(web.FS, "templates/pages/*.html")
	if err != nil {
		panic(err)
	}
	pages = make(map[string]*template.Template, len(files))
	for _, file := range files {
		name := strings.TrimSuffix(path.Base(file), ".html")
		pages[name] = template.Must(template.New(name).Funcs(funcs).
			ParseFS(web.FS, "templates/layout.html", "templates/partials.html", file))
	}
}

// dict lets a template pass several named values to a partial.
func dict(pairs ...any) (map[string]any, error) {
	if len(pairs)%2 != 0 {
		return nil, errors.New("dict needs key/value pairs")
	}
	m := make(map[string]any, len(pairs)/2)
	for i := 0; i < len(pairs); i += 2 {
		key, ok := pairs[i].(string)
		if !ok {
			return nil, fmt.Errorf("dict key %v is not a string", pairs[i])
		}
		m[key] = pairs[i+1]
	}
	return m, nil
}

func render(c *gin.Context, status int, page string, data gin.H) {
	data["Admin"] = currentAdmin(c)
	data["AdminName"] = c.GetString(adminNameKey)
	data["SignInEnabled"] = config.SignInEnabled()
	if data["Admin"] != "" {
		data["SchemaBehind"] = schemaBehind(c)
	}
	var buf bytes.Buffer
	if err := pages[page].ExecuteTemplate(&buf, "layout", data); err != nil {
		slog.Error("failed to render page", "page", page, "error", err)
		c.String(http.StatusInternalServerError, "failed to render page")
		return
	}
	c.Data(status, "text/html; charset=utf-8", buf.Bytes())
}

type schemaLag struct {
	DB       *service.Database
	Current  int64
	Required int64
}

// schemaBehind lists every database whose applied schema is older than this
// build expects, so every page can point at the pending migrations. An
// unreachable ClickHouse is left to its own pages rather than flagged here.
func schemaBehind(c *gin.Context) []schemaLag {
	ctx := c.Request.Context()
	var lags []schemaLag
	if sqlDB, err := database.DB.DB(); err == nil {
		var behind *dbversion.BehindError
		if errors.As(dbversion.Require(ctx, sqlDB, config.SchemaVersion), &behind) {
			lags = append(lags, schemaLag{service.Postgres, behind.Current, behind.Required})
		}
	}
	if current, err := service.ClickHouseSchemaVersion(ctx); err == nil && current < config.ClickHouseSchemaVersion {
		lags = append(lags, schemaLag{service.ClickHouse, current, config.ClickHouseSchemaVersion})
	}
	return lags
}

// formatNumber groups digits in threes, so limits in the millions read at a glance.
func formatNumber(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func formatBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGTPE"[exp])
}

func renderError(c *gin.Context, err error) {
	if errors.Is(err, service.ErrNotFound) {
		render(c, http.StatusNotFound, "error", gin.H{"Title": "Not found", "Message": "Nothing exists at " + c.Request.URL.Path})
		return
	}
	if errors.Is(err, service.ErrInvalidFlagTarget) {
		render(c, http.StatusBadRequest, "error", gin.H{"Title": "Invalid target", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrInvalidRateLimit) {
		render(c, http.StatusBadRequest, "error", gin.H{"Title": "Invalid rate limit", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrInvalidMigration) {
		render(c, http.StatusBadRequest, "error", gin.H{"Title": "Invalid request", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrSchemaChanged) {
		render(c, http.StatusConflict, "error", gin.H{"Title": "Schema changed", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrMigrationRunning) {
		render(c, http.StatusConflict, "error", gin.H{"Title": "Migration in progress", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrJobNotDead) || errors.Is(err, service.ErrNotScheduled) {
		render(c, http.StatusConflict, "error", gin.H{"Title": "Can't do that", "Message": err.Error()})
		return
	}
	if errors.Is(err, service.ErrNotConfigured) {
		render(c, http.StatusNotFound, "error", gin.H{"Title": "Not configured", "Message": "Set CLICKHOUSE_URL to manage ClickHouse from admin."})
		return
	}
	slog.Error("admin request failed", "path", c.Request.URL.Path, "error", err)
	render(c, http.StatusInternalServerError, "error", gin.H{"Title": "Something went wrong", "Message": err.Error()})
}

func pageNumber(c *gin.Context) int {
	page, err := strconv.Atoi(c.Query("page"))
	if err != nil || page < 1 {
		return 1
	}
	return page
}

func pagerURLs(c *gin.Context, page int, more bool) (prev, next string) {
	link := func(p int) string {
		u := *c.Request.URL
		q := u.Query()
		q.Set("page", strconv.Itoa(p))
		u.RawQuery = q.Encode()
		return link(u.RequestURI())
	}
	if page > 1 {
		prev = link(page - 1)
	}
	if more {
		next = link(page + 1)
	}
	return prev, next
}

func formatTime(v any) string {
	switch t := v.(type) {
	case time.Time:
		return t.UTC().Format("2006-01-02 15:04:05 UTC")
	case *time.Time:
		if t != nil {
			return formatTime(*t)
		}
	}
	return ""
}

func ago(v any) string {
	var t time.Time
	switch tv := v.(type) {
	case time.Time:
		t = tv
	case *time.Time:
		if tv == nil {
			return ""
		}
		t = *tv
	default:
		return ""
	}
	d := time.Since(t)
	future := d < 0
	if future {
		d = -d
	}
	var s string
	switch {
	case d < time.Minute:
		s = fmt.Sprintf("%ds", int(d.Seconds()))
	case d < time.Hour:
		s = fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		s = fmt.Sprintf("%dh", int(d.Hours()))
	case d < 60*24*time.Hour:
		s = fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.UTC().Format("2006-01-02")
	}
	if future {
		return "in " + s
	}
	return s + " ago"
}

type cell struct {
	Text string
	Full string
	Null bool
	Link string
}

const maxBytesShown = 12

func formatCell(v any) cell {
	switch val := v.(type) {
	case nil:
		return cell{Null: true}
	case []byte:
		full := `\x` + hex.EncodeToString(val)
		text := full
		if len(val) > maxBytesShown {
			text = `\x` + hex.EncodeToString(val[:maxBytesShown]) + "…"
		}
		return cell{Text: text, Full: full}
	case time.Time:
		return cell{Text: formatTime(val), Full: formatTime(val)}
	case string:
		return cell{Text: val, Full: val, Link: idLink(val)}
	default:
		s := fmt.Sprint(val)
		return cell{Text: s, Full: s}
	}
}

// idLink turns prefixed IDs found in raw rows into links to their pages.
func idLink(s string) string {
	if strings.ContainsAny(s, " /") {
		return ""
	}
	switch {
	case strings.HasPrefix(s, "ent_"):
		return link("/entities/" + s)
	case strings.HasPrefix(s, "ses_"):
		return link("/sessions/" + s)
	case strings.HasPrefix(s, "org_"):
		return link("/orgs/" + s)
	case strings.HasPrefix(s, "veh_"):
		return link("/vehicles/" + s)
	case strings.HasPrefix(s, "vid_"):
		return link("/videos/" + s)
	}
	return ""
}

const repositoryURL = "https://github.com/Gaucho-Racing/Mapache"

type buildLabel struct {
	Name string
	// Env is "development", "staging" or "production".
	Env         string
	Version     string
	CommitShort string
	CommitURL   string
	BuiltAt     string
}

// currentBuild names the environment from how the binary was built: release
// builds carry a version, other CI builds only a commit, local builds neither.
func currentBuild() buildLabel {
	info := buildinfo.Get()
	label := buildLabel{Name: "MAPACHE DEVELOPMENT", Env: "development"}
	if info.Commit == "unknown" {
		return label
	}
	label.CommitShort = info.CommitShort
	label.CommitURL = repositoryURL + "/commit/" + info.Commit
	if info.BuiltAt != "unknown" {
		label.BuiltAt = info.BuiltAt
	}
	if info.Version != "" {
		label.Name = "MAPACHE PRODUCTION"
		label.Env = "production"
		label.Version = "v" + info.Version
	} else {
		label.Name = "MAPACHE STAGING"
		label.Env = "staging"
	}
	return label
}
