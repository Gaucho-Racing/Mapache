package service

import (
	"context"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	chparser "github.com/AfterShip/clickhouse-sql-parser/parser"
	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/gaucho-racing/mapache/pkg/signal"
	"github.com/gaucho-racing/mapache/query/config"
	"github.com/gaucho-racing/mapache/query/database"
)

// Virtual tables a SQL query reads instead of storage. readings is one row
// per reading; signals is one row per time bucket with a column per signal.
const (
	tableReadings = "readings"
	tableSignals  = "signals"
)

var signalName = regexp.MustCompile(`^[a-z0-9_]+(\.[a-z0-9_]+)*$`)

// deniedFunctions reach outside the vehicle's readings: files, URLs,
// dictionaries, server state or other tables. Matched by lowercase prefix.
var deniedFunctions = []string{
	"file", "url", "s3", "hdfs", "azure", "gcs", "dictget", "dicthas", "dictisin", "joinget",
	"getsetting", "getmacro", "getserver", "getclient", "getos", "currentuser", "currentdatabase",
	"currentschemas", "currentroles", "enabledroles", "defaultroles", "currentprofiles", "enabledprofiles",
	"defaultprofiles", "hascolumnintable", "sleep", "hostname", "fqdn", "filesystem", "serveruuid", "tcpport",
	"buildid", "displayname", "zookeeper", "generateserialid", "catboost", "modelevaluate", "evalml",
	"addressto", "demangle", "globalvariable", "shardnum", "shardcount", "getmergetree", "uptime",
}

type SQLRequest struct {
	SQL  string     `json:"sql"`
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
	// Resolution is the bucket width of the signals table.
	Resolution string `json:"resolution"`
}

type SQLColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
	// Kind is time, number, text or other, for picking a chart.
	Kind string `json:"kind"`
}

type SQLResponse struct {
	Columns   []SQLColumn `json:"columns"`
	Rows      [][]any     `json:"rows"`
	Truncated bool        `json:"truncated"`
	Stats     *Stats      `json:"stats"`
	Signals   []string    `json:"signals"`
}

// sandbox is a parsed query checked against what it may read, with the
// edits that turn it into SQL for storage.
type sandbox struct {
	src         string
	known       map[string]bool
	edits       []edit
	usesSignals bool
	usesRead    bool
	star        bool
	signals     []string
	cteNames    map[string]bool
	withPos     int
}

type edit struct {
	from, to int
	text     string
}

func sqlError(format string, args ...any) error {
	return &ValidationError{Message: fmt.Sprintf(format, args...)}
}

// prepare checks src and rewrites it so signal names become quoted columns
// and the virtual tables resolve to the vehicle's readings.
func prepare(src string, known map[string]bool) (*sandbox, error) {
	stmts, err := chparser.NewParser(src).ParseStmts()
	if err != nil {
		return nil, sqlError("%s", strings.TrimSpace(err.Error()))
	}
	if len(stmts) != 1 {
		return nil, sqlError("send exactly one SELECT statement")
	}
	root, ok := stmts[0].(*chparser.SelectQuery)
	if !ok {
		return nil, sqlError("only SELECT queries can run here")
	}
	s := &sandbox{src: src, known: known, cteNames: map[string]bool{}, withPos: -1}
	if root.With != nil {
		s.withPos = int(root.With.WithPos)
	}

	aliases := map[string]bool{tableSignals: true, tableReadings: true}
	chparser.Walk(root, func(n chparser.Expr) bool {
		switch v := n.(type) {
		case *chparser.CTEStmt:
			if id, ok := v.Alias.(*chparser.Ident); ok {
				s.cteNames[strings.ToLower(id.Name)] = true
			}
			if id, ok := v.Expr.(*chparser.Ident); ok {
				s.cteNames[strings.ToLower(id.Name)] = true
			}
		case *chparser.TableExpr:
			if v.Alias != nil {
				if id, ok := v.Alias.Alias.(*chparser.Ident); ok {
					aliases[id.Name] = true
				}
			}
			if a, ok := v.Expr.(*chparser.AliasExpr); ok {
				if id, ok := a.Alias.(*chparser.Ident); ok {
					aliases[id.Name] = true
				}
			}
		}
		return true
	})
	for name := range s.cteNames {
		if name == tableSignals || name == tableReadings {
			return nil, sqlError("%s is a built-in table; name your CTE something else", name)
		}
		aliases[name] = true
	}

	var failure error
	chparser.Walk(root, func(n chparser.Expr) bool {
		if failure != nil {
			return false
		}
		switch v := n.(type) {
		case *chparser.SelectQuery:
			switch {
			case v.Settings != nil || v.OutputSettings != nil:
				failure = sqlError("SETTINGS is not allowed; limits are set for you")
			case v.Format != nil:
				failure = sqlError("FORMAT is not allowed; results always come back as a table")
			case v.IntoOutfile != nil:
				failure = sqlError("INTO OUTFILE is not allowed")
			}
		case *chparser.TableFunctionExpr:
			failure = sqlError("table functions such as %s are not allowed; read from signals or readings", chparser.Format(v.Name))
		case *chparser.TableIdentifier:
			name := strings.ToLower(v.Table.Name)
			switch {
			case v.Database != nil:
				failure = sqlError("%s is not readable here; read from signals or readings", chparser.Format(v))
			case name == tableSignals:
				s.usesSignals = true
			case name == tableReadings:
				s.usesRead = true
			case !s.cteNames[name]:
				failure = sqlError("there is no table %s; read from signals (a column per signal) or readings (a row per reading)", v.Table.Name)
			}
		case *chparser.FunctionExpr:
			name := strings.ToLower(v.Name.Name)
			for _, d := range deniedFunctions {
				if strings.HasPrefix(name, d) {
					failure = sqlError("the function %s is not allowed here", v.Name.Name)
					return false
				}
			}
		case *chparser.BinaryOperation:
			if strings.EqualFold(string(v.Operation), "IN") {
				switch r := v.RightExpr.(type) {
				case *chparser.Ident:
					if !s.cteNames[strings.ToLower(r.Name)] {
						failure = sqlError("IN %s reads a table; use a list or a subquery", r.Name)
					}
				case *chparser.Path, *chparser.TableIdentifier, *chparser.NestedIdentifier:
					failure = sqlError("IN may only take a list or a subquery")
				}
			}
		case *chparser.Path:
			s.rewritePath(v, aliases)
		case *chparser.Ident:
			switch {
			case v.Name == "*" && v.QuoteType == 0:
				s.star = true
			case s.known[v.Name] && strings.Contains(v.Name, "."):
				s.addSignal(v.Name)
			case s.known[v.Name] && v.QuoteType == 1:
				s.addSignal(v.Name)
			}
		}
		return true
	})
	if failure != nil {
		return nil, failure
	}
	if !s.usesSignals && !s.usesRead {
		return nil, sqlError("read from signals (a column per signal) or readings (a row per reading)")
	}
	return s, nil
}

func (s *sandbox) addSignal(name string) {
	if !slices.Contains(s.signals, name) {
		s.signals = append(s.signals, name)
	}
}

// rewritePath quotes a dotted signal name, optionally behind a table alias,
// so ClickHouse reads it as one column rather than table.column.
func (s *sandbox) rewritePath(p *chparser.Path, aliases map[string]bool) {
	names := make([]string, len(p.Fields))
	for i, f := range p.Fields {
		names[i] = f.Name
	}
	from, to := int(p.Pos()), int(p.End())
	if full := strings.Join(names, "."); s.known[full] {
		s.addSignal(full)
		s.edits = append(s.edits, edit{from, to, "`" + full + "`"})
		return
	}
	if len(names) > 2 && aliases[names[0]] {
		if rest := strings.Join(names[1:], "."); s.known[rest] {
			s.addSignal(rest)
			s.edits = append(s.edits, edit{int(p.Fields[1].Pos()), to, "`" + rest + "`"})
		}
	}
}

// build returns the statement to run: the virtual tables as CTEs, then the
// user's query with its signal names quoted.
func (s *sandbox) build(resolution time.Duration, bounded bool, maxColumns int, sources Sources) (string, error) {
	body := s.src
	slices.SortFunc(s.edits, func(a, b edit) int { return b.from - a.from })
	for _, e := range s.edits {
		body = body[:e.from] + e.text + body[e.to:]
	}
	if s.star && s.usesSignals {
		all := make([]string, 0, len(s.known))
		for n := range s.known {
			if !signal.IsUniversal(n) {
				all = append(all, n)
			}
		}
		sort.Strings(all)
		for _, n := range all {
			s.addSignal(n)
		}
	}
	if len(s.signals) > maxColumns {
		return "", sqlError("the query reads %d signal columns; the limit is %d", len(s.signals), maxColumns)
	}
	timeFilter := ""
	if bounded {
		timeFilter = " AND ts >= {from:DateTime64(6, 'UTC')} AND ts < {to:DateTime64(6, 'UTC')}"
	}
	var ctes []string
	if s.usesRead {
		ctes = append(ctes, tableReadings+` AS (
  SELECT ts, name, value, device_id, upload_id, can_schema_id
  FROM signal
  WHERE org_id = {org_id:String} AND vehicle_id = {vehicle_id:String}`+timeFilter+`
)`)
	}
	if s.usesSignals {
		cols := []string{fmt.Sprintf("toStartOfInterval(ts, toIntervalMillisecond(%d)) AS bucket", resolution.Milliseconds())}
		outer := []string{"bucket AS ts"}
		var names []string
		for _, n := range s.signals {
			src := sources.of(n)
			if !signalName.MatchString(n) || !signalName.MatchString(src.Name) {
				return "", sqlError("%s is not a signal name", n)
			}
			cols = append(cols, fmt.Sprintf("avgIfOrNull(%s, name = '%s') AS `%s`", src.valueSQL(), src.Name, n))
			outer = append(outer, "`"+n+"`")
			if quoted := "'" + src.Name + "'"; !slices.Contains(names, quoted) {
				names = append(names, quoted)
			}
		}
		nameFilter := ""
		if len(names) > 0 {
			nameFilter = " AND name IN (" + strings.Join(names, ", ") + ")"
		}
		ctes = append(ctes, tableSignals+` AS (
  SELECT `+strings.Join(outer, ", ")+`
  FROM (
    SELECT `+strings.Join(cols, ",\n      ")+`
    FROM signal
    WHERE org_id = {org_id:String} AND vehicle_id = {vehicle_id:String}`+nameFilter+timeFilter+`
    GROUP BY bucket
  )
  ORDER BY ts
)`)
	}
	with := strings.Join(ctes, ",\n")
	if s.withPos >= 0 {
		after := s.withPos + len("WITH")
		return body[:after] + "\n" + with + ",\n" + body[after:], nil
	}
	return "WITH " + with + "\n" + body, nil
}

// KnownSignals is every signal name the vehicle has recorded, plus the
// universal signals.
func KnownSignals(ctx context.Context, orgID, vehicleID string) (map[string]bool, error) {
	rows, err := database.CH.Query(ctx, `SELECT DISTINCT name FROM signal WHERE org_id = ? AND vehicle_id = ?`, orgID, vehicleID)
	if err != nil {
		return nil, fmt.Errorf("list signals: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for _, n := range UniversalNames() {
		out[n] = true
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, fmt.Errorf("list signals: %w", err)
		}
		out[n] = true
	}
	return out, rows.Err()
}

// RunSQL runs one sandboxed query over a vehicle's readings.
func RunSQL(ctx context.Context, orgID, vehicleID string, req SQLRequest) (*SQLResponse, error) {
	start := time.Now()
	if strings.TrimSpace(req.SQL) == "" {
		return nil, sqlError("write a query")
	}
	resolution := 100 * time.Millisecond
	if req.Resolution != "" {
		d, err := time.ParseDuration(req.Resolution)
		if err != nil || d < time.Millisecond {
			return nil, sqlError("resolution must be a duration of at least 1ms, such as 100ms")
		}
		resolution = d
	}
	bounded := req.From != nil && req.To != nil
	if bounded && !req.To.After(*req.From) {
		return nil, sqlError("to must be after from")
	}
	known, err := KnownSignals(ctx, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	s, err := prepare(req.SQL, known)
	if err != nil {
		return nil, err
	}
	sources, err := Resolve(ctx, orgID, vehicleID, s.signals)
	if err != nil {
		return nil, err
	}
	sql, err := s.build(resolution, bounded, 256, sources)
	if err != nil {
		return nil, err
	}
	params := clickhouse.Parameters{"org_id": orgID, "vehicle_id": vehicleID}
	if bounded {
		params["from"] = req.From.UTC().Format("2006-01-02 15:04:05.000000")
		params["to"] = req.To.UTC().Format("2006-01-02 15:04:05.000000")
	}
	stats := &Stats{Statements: []string{sql}}
	qctx := clickhouse.Context(stats.context(ctx),
		clickhouse.WithParameters(params),
		clickhouse.WithSettings(clickhouse.Settings{
			"readonly":                      2,
			"max_execution_time":            int(config.MaxSQLDuration.Seconds()),
			"max_rows_to_read":              config.MaxSQLRowsRead,
			"max_result_rows":               config.MaxSQLRows + 1,
			"result_overflow_mode":          "break",
			"max_memory_usage":              4_000_000_000,
			"enable_global_with_statement":  1,
			"allow_introspection_functions": 0,
		}),
		clickhouse.WithProgress(func(p *clickhouse.Progress) {
			stats.rowsCounter.Add(p.Rows)
			stats.bytesCounter.Add(p.Bytes)
		}),
	)
	queryStart := time.Now()
	rows, err := database.CH.Query(qctx, sql)
	if err != nil {
		return nil, storageError(err)
	}
	defer rows.Close()
	types := rows.ColumnTypes()
	resp := &SQLResponse{Columns: make([]SQLColumn, len(types)), Rows: [][]any{}, Stats: stats, Signals: s.signals}
	dest := make([]any, len(types))
	for i, t := range types {
		resp.Columns[i] = SQLColumn{Name: t.Name(), Type: t.DatabaseTypeName(), Kind: kindOf(t.DatabaseTypeName())}
		dest[i] = reflect.New(t.ScanType()).Interface()
	}
	for rows.Next() {
		if len(resp.Rows) == config.MaxSQLRows {
			resp.Truncated = true
			break
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, storageError(err)
		}
		row := make([]any, len(dest))
		for i, d := range dest {
			row[i] = jsonValue(reflect.ValueOf(d).Elem().Interface())
		}
		resp.Rows = append(resp.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return nil, storageError(err)
	}
	stats.StorageMS = ms(time.Since(queryStart))
	stats.finish(start)
	return resp, nil
}

// storageError turns what ClickHouse refuses about the query itself into
// something the author can fix, keeping outages as errors.
func storageError(err error) error {
	var ex *clickhouse.Exception
	if errors.As(err, &ex) {
		msg := ex.Message
		for _, cut := range []string{" in scope ", "(version ", ". Stack trace"} {
			if i := strings.Index(msg, cut); i > 0 {
				msg = strings.TrimSpace(msg[:i])
			}
		}
		msg = strings.ReplaceAll(msg, "mapache.signal", "storage")
		return &ValidationError{Message: msg}
	}
	return fmt.Errorf("run sql: %w", err)
}

func kindOf(t string) string {
	base := strings.TrimSuffix(strings.TrimPrefix(t, "Nullable("), ")")
	base = strings.TrimSuffix(strings.TrimPrefix(base, "LowCardinality("), ")")
	switch {
	case strings.HasPrefix(base, "DateTime"), base == "Date", base == "Date32":
		return "time"
	case strings.HasPrefix(base, "Int"), strings.HasPrefix(base, "UInt"), strings.HasPrefix(base, "Float"),
		strings.HasPrefix(base, "Decimal"), base == "Bool":
		return "number"
	case base == "String", strings.HasPrefix(base, "FixedString"), strings.HasPrefix(base, "Enum"), base == "UUID":
		return "text"
	}
	return "other"
}

// jsonValue makes a scanned value encodable: times become unix ms, NaN and
// infinities null, and nullable pointers their value.
func jsonValue(v any) any {
	rv := reflect.ValueOf(v)
	for rv.IsValid() && rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		rv = rv.Elem()
	}
	if !rv.IsValid() {
		return nil
	}
	switch x := rv.Interface().(type) {
	case time.Time:
		return float64(x.UnixMicro()) / 1000
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil
		}
		return x
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		return f
	case []byte:
		return string(x)
	case fmt.Stringer:
		if rv.Kind() == reflect.Struct {
			return x.String()
		}
	}
	switch rv.Kind() {
	case reflect.Slice, reflect.Array:
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = jsonValue(rv.Index(i).Interface())
		}
		return out
	case reflect.Map:
		out := map[string]any{}
		for _, k := range rv.MapKeys() {
			out[fmt.Sprint(k.Interface())] = jsonValue(rv.MapIndex(k).Interface())
		}
		return out
	}
	return rv.Interface()
}
