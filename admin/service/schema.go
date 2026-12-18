package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/gaucho-racing/mapache/admin/database"
)

// exactCountThreshold keeps the tables page fast once telemetry tables are
// huge: above it, Postgres's planner estimate is shown instead of count(*).
const exactCountThreshold = 100_000

type Table struct {
	Schema        string
	Name          string
	Columns       int
	Rows          int64
	RowsEstimated bool
	SizeBytes     int64
	SizePercent   float64
}

type PostgresInfo struct {
	ServerVersion string
	Database      string
	SizeBytes     int64
	Tables        []Table
	Migrations    *MigrationStatus
}

func GetPostgresInfo(ctx context.Context) (*PostgresInfo, error) {
	var server struct {
		ServerVersion string
		Database      string
		SizeBytes     int64
	}
	err := database.DB.WithContext(ctx).Raw(`
		SELECT split_part(current_setting('server_version'), ' ', 1) AS server_version, current_database() AS database,
			pg_database_size(current_database()) AS size_bytes`).Scan(&server).Error
	if err != nil {
		return nil, fmt.Errorf("load postgres info: %w", err)
	}
	info := PostgresInfo{ServerVersion: server.ServerVersion, Database: server.Database, SizeBytes: server.SizeBytes}
	if info.Tables, err = ListTables(ctx); err != nil {
		return nil, err
	}
	if info.Migrations, err = GetMigrationStatus(ctx, Postgres); err != nil {
		return nil, err
	}
	return &info, nil
}

func ListTables(ctx context.Context) ([]Table, error) {
	var rows []struct {
		Schema    string
		Name      string
		Columns   int
		Estimate  int64
		SizeBytes int64
	}
	err := database.DB.WithContext(ctx).Raw(`
		SELECT t.table_schema AS schema, t.table_name AS name,
			(SELECT count(*) FROM information_schema.columns c
				WHERE c.table_schema = t.table_schema AND c.table_name = t.table_name) AS columns,
			COALESCE(cl.reltuples, -1)::bigint AS estimate,
			COALESCE(pg_total_relation_size(cl.oid), 0) AS size_bytes
		FROM information_schema.tables t
		LEFT JOIN pg_namespace n ON n.nspname = t.table_schema
		LEFT JOIN pg_class cl ON cl.relnamespace = n.oid AND cl.relname = t.table_name
		WHERE t.table_type = 'BASE TABLE' AND t.table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY t.table_schema, t.table_name`).
		Scan(&rows).Error
	if err != nil {
		return nil, fmt.Errorf("list tables: %w", err)
	}
	var largest int64
	for _, r := range rows {
		largest = max(largest, r.SizeBytes)
	}
	tables := make([]Table, 0, len(rows))
	for _, r := range rows {
		t := Table{Schema: r.Schema, Name: r.Name, Columns: r.Columns, Rows: r.Estimate, RowsEstimated: true, SizeBytes: r.SizeBytes}
		if largest > 0 {
			t.SizePercent = 100 * float64(r.SizeBytes) / float64(largest)
		}
		if r.Estimate < exactCountThreshold {
			if err := database.DB.WithContext(ctx).Raw(`SELECT count(*) FROM ` + qualified(r.Schema, r.Name)).Scan(&t.Rows).Error; err != nil {
				return nil, fmt.Errorf("count %s.%s: %w", r.Schema, r.Name, err)
			}
			t.RowsEstimated = false
		}
		tables = append(tables, t)
	}
	return tables, nil
}

type Column struct {
	Name       string
	Type       string
	Nullable   bool
	Default    *string
	PrimaryKey bool
}

type Constraint struct {
	Name       string
	Definition string
}

type Index struct {
	Name       string
	Definition string
}

type ForeignKey struct {
	Name       string
	FromSchema string
	FromTable  string
	ToSchema   string
	ToTable    string
	Definition string
}

type TableDetail struct {
	Table
	Columns      []Column
	Constraints  []Constraint
	Indexes      []Index
	References   []ForeignKey
	ReferencedBy []ForeignKey
}

func GetTable(ctx context.Context, schema, name string) (*TableDetail, error) {
	tables, err := ListTables(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tables, func(t Table) bool { return t.Schema == schema && t.Name == name })
	if i < 0 {
		return nil, ErrNotFound
	}
	detail := &TableDetail{Table: tables[i]}
	db := database.DB.WithContext(ctx)
	args := []any{sql.Named("schema", schema), sql.Named("table", name)}

	err = db.Raw(`
		SELECT c.column_name AS name,
			CASE WHEN c.data_type = 'USER-DEFINED' THEN c.udt_name ELSE c.data_type END AS type, c.is_nullable = 'YES' AS nullable,
			c.column_default AS default,
			EXISTS (
				SELECT 1 FROM pg_index i
				JOIN pg_attribute a ON a.attrelid = i.indrelid AND a.attnum = ANY (i.indkey)
				WHERE i.indrelid = format('%I.%I', CAST(@schema AS text), CAST(@table AS text))::regclass
					AND i.indisprimary AND a.attname = c.column_name
			) AS primary_key
		FROM information_schema.columns c
		WHERE c.table_schema = @schema AND c.table_name = @table
		ORDER BY c.ordinal_position`, args...).Scan(&detail.Columns).Error
	if err != nil {
		return nil, fmt.Errorf("list columns of %s.%s: %w", schema, name, err)
	}

	err = db.Raw(`
		SELECT c.conname AS name, pg_get_constraintdef(c.oid) AS definition
		FROM pg_constraint c
		WHERE c.conrelid = format('%I.%I', CAST(@schema AS text), CAST(@table AS text))::regclass
		ORDER BY c.contype, c.conname`, args...).Scan(&detail.Constraints).Error
	if err != nil {
		return nil, fmt.Errorf("list constraints of %s.%s: %w", schema, name, err)
	}

	err = db.Raw(`
		SELECT indexname AS name, indexdef AS definition
		FROM pg_indexes WHERE schemaname = @schema AND tablename = @table
		ORDER BY indexname`, args...).Scan(&detail.Indexes).Error
	if err != nil {
		return nil, fmt.Errorf("list indexes of %s.%s: %w", schema, name, err)
	}

	var keys []ForeignKey
	err = db.Raw(`
		SELECT c.conname AS name, fn.nspname AS from_schema, f.relname AS from_table,
			tn.nspname AS to_schema, t.relname AS to_table, pg_get_constraintdef(c.oid) AS definition
		FROM pg_constraint c
		JOIN pg_class f ON f.oid = c.conrelid JOIN pg_namespace fn ON fn.oid = f.relnamespace
		JOIN pg_class t ON t.oid = c.confrelid JOIN pg_namespace tn ON tn.oid = t.relnamespace
		WHERE c.contype = 'f' AND format('%I.%I', CAST(@schema AS text), CAST(@table AS text))::regclass IN (c.conrelid, c.confrelid)
		ORDER BY fn.nspname, f.relname, c.conname`, args...).Scan(&keys).Error
	if err != nil {
		return nil, fmt.Errorf("list foreign keys of %s.%s: %w", schema, name, err)
	}
	for _, k := range keys {
		if k.FromSchema == schema && k.FromTable == name {
			detail.References = append(detail.References, k)
		}
		if k.ToSchema == schema && k.ToTable == name {
			detail.ReferencedBy = append(detail.ReferencedBy, k)
		}
	}
	return detail, nil
}

type RowPage struct {
	Columns []string
	Rows    [][]any
	More    bool
}

// GetRows reads a page of any table. Only call it with a table that came back
// from GetTable, since the identifiers are interpolated into the query.
func GetRows(ctx context.Context, t *TableDetail, page int) (*RowPage, error) {
	query := fmt.Sprintf("SELECT * FROM %s %s LIMIT %d OFFSET %d",
		qualified(t.Schema, t.Name), orderBy(t.Columns), PageSize+1, offset(page))
	rows, err := database.DB.WithContext(ctx).Raw(query).Rows()
	if err != nil {
		return nil, fmt.Errorf("read %s.%s: %w", t.Schema, t.Name, err)
	}
	defer rows.Close()

	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	result := &RowPage{Columns: columns}
	for rows.Next() {
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, fmt.Errorf("scan %s.%s: %w", t.Schema, t.Name, err)
		}
		result.Rows = append(result.Rows, values)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result.Rows, result.More = trimPage(result.Rows)
	return result, nil
}

func orderBy(columns []Column) string {
	var keys []string
	for _, c := range columns {
		if c.Name == "created_at" {
			return "ORDER BY created_at DESC"
		}
		if c.PrimaryKey {
			keys = append(keys, quoteIdent(c.Name))
		}
	}
	if len(keys) == 0 {
		return ""
	}
	return "ORDER BY " + strings.Join(keys, ", ")
}

func qualified(schema, table string) string {
	return quoteIdent(schema) + "." + quoteIdent(table)
}

func quoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
