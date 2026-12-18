package service

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gaucho-racing/mapache/admin/database"
)

type ClickHouseTable struct {
	Name              string
	Engine            string
	Columns           int64
	Rows              int64
	Parts             int64
	SizeBytes         int64
	CompressedBytes   int64
	UncompressedBytes int64
	SizePercent       float64
}

func (t ClickHouseTable) Ratio() float64 {
	if t.CompressedBytes == 0 {
		return 0
	}
	return float64(t.UncompressedBytes) / float64(t.CompressedBytes)
}

type ClickHouseInfo struct {
	ServerVersion string
	Database      string
	SizeBytes     int64
	Tables        []ClickHouseTable
	Migrations    *MigrationStatus
}

func clickHouse() (*sql.DB, error) {
	if database.CH == nil {
		return nil, ErrNotConfigured
	}
	return database.CH, nil
}

// PingClickHouse bounds the check so an unreachable server can't stall pages
// that only want to know whether it is up.
func PingClickHouse(ctx context.Context) error {
	db, err := clickHouse()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return db.PingContext(ctx)
}

func GetClickHouseInfo(ctx context.Context) (*ClickHouseInfo, error) {
	db, err := clickHouse()
	if err != nil {
		return nil, err
	}
	if err := PingClickHouse(ctx); err != nil {
		return nil, fmt.Errorf("connect to clickhouse: %w", err)
	}
	info := &ClickHouseInfo{}
	err = db.QueryRowContext(ctx, `
		SELECT version(), currentDatabase(),
			(SELECT toInt64(sum(bytes_on_disk)) FROM system.parts WHERE database = currentDatabase() AND active)`).
		Scan(&info.ServerVersion, &info.Database, &info.SizeBytes)
	if err != nil {
		return nil, fmt.Errorf("load clickhouse info: %w", err)
	}
	if info.Tables, err = listClickHouseTables(ctx, db); err != nil {
		return nil, err
	}
	if info.Migrations, err = GetMigrationStatus(ctx, ClickHouse); err != nil {
		return nil, err
	}
	return info, nil
}

func listClickHouseTables(ctx context.Context, db *sql.DB) ([]ClickHouseTable, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT t.name, t.engine, toInt64(c.columns), toInt64(ifNull(t.total_rows, 0)), toInt64(p.parts),
			toInt64(ifNull(t.total_bytes, 0)), toInt64(c.compressed), toInt64(c.uncompressed)
		FROM system.tables t
		LEFT JOIN (
			SELECT table, count() AS columns, sum(data_compressed_bytes) AS compressed, sum(data_uncompressed_bytes) AS uncompressed
			FROM system.columns WHERE database = currentDatabase() GROUP BY table
		) c ON c.table = t.name
		LEFT JOIN (
			SELECT table, count() AS parts FROM system.parts WHERE database = currentDatabase() AND active GROUP BY table
		) p ON p.table = t.name
		WHERE t.database = currentDatabase() AND NOT t.is_temporary
		ORDER BY t.name`)
	if err != nil {
		return nil, fmt.Errorf("list clickhouse tables: %w", err)
	}
	defer rows.Close()
	var tables []ClickHouseTable
	var largest int64
	for rows.Next() {
		var t ClickHouseTable
		if err := rows.Scan(&t.Name, &t.Engine, &t.Columns, &t.Rows, &t.Parts, &t.SizeBytes, &t.CompressedBytes, &t.UncompressedBytes); err != nil {
			return nil, fmt.Errorf("scan clickhouse table: %w", err)
		}
		largest = max(largest, t.SizeBytes)
		tables = append(tables, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if largest > 0 {
		for i := range tables {
			tables[i].SizePercent = 100 * float64(tables[i].SizeBytes) / float64(largest)
		}
	}
	return tables, nil
}

type ClickHouseColumn struct {
	Name              string
	Type              string
	Default           string
	Codec             string
	SortingKey        bool
	CompressedBytes   int64
	UncompressedBytes int64
}

func (c ClickHouseColumn) Ratio() float64 {
	if c.CompressedBytes == 0 {
		return 0
	}
	return float64(c.UncompressedBytes) / float64(c.CompressedBytes)
}

type ClickHousePartition struct {
	Partition string
	Parts     int64
	Rows      int64
	SizeBytes int64
}

type ClickHouseTableDetail struct {
	ClickHouseTable
	SortingKey   string
	PartitionKey string
	CreateQuery  string
	Columns      []ClickHouseColumn
	Partitions   []ClickHousePartition
}

func GetClickHouseTable(ctx context.Context, name string) (*ClickHouseTableDetail, error) {
	db, err := clickHouse()
	if err != nil {
		return nil, err
	}
	tables, err := listClickHouseTables(ctx, db)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tables, func(t ClickHouseTable) bool { return t.Name == name })
	if i < 0 {
		return nil, ErrNotFound
	}
	detail := &ClickHouseTableDetail{ClickHouseTable: tables[i]}

	err = db.QueryRowContext(ctx, `
		SELECT sorting_key, partition_key FROM system.tables WHERE database = currentDatabase() AND name = ?`, name).
		Scan(&detail.SortingKey, &detail.PartitionKey)
	if err != nil {
		return nil, fmt.Errorf("load keys of %s: %w", name, err)
	}
	// The name is safe to interpolate: it matched a table that exists.
	if err := db.QueryRowContext(ctx, "SHOW CREATE TABLE `"+strings.ReplaceAll(name, "`", "\\`")+"`").Scan(&detail.CreateQuery); err != nil {
		return nil, fmt.Errorf("show create table %s: %w", name, err)
	}

	rows, err := db.QueryContext(ctx, `
		SELECT name, type, if(default_kind = '', '', default_kind || ' ' || default_expression), compression_codec,
			is_in_sorting_key = 1, toInt64(data_compressed_bytes), toInt64(data_uncompressed_bytes)
		FROM system.columns WHERE database = currentDatabase() AND table = ?
		ORDER BY position`, name)
	if err != nil {
		return nil, fmt.Errorf("list columns of %s: %w", name, err)
	}
	for rows.Next() {
		var c ClickHouseColumn
		if err := rows.Scan(&c.Name, &c.Type, &c.Default, &c.Codec, &c.SortingKey, &c.CompressedBytes, &c.UncompressedBytes); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan column of %s: %w", name, err)
		}
		detail.Columns = append(detail.Columns, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	rows, err = db.QueryContext(ctx, `
		SELECT partition, toInt64(count()), toInt64(sum(rows)), toInt64(sum(bytes_on_disk))
		FROM system.parts WHERE database = currentDatabase() AND table = ? AND active
		GROUP BY partition ORDER BY partition DESC`, name)
	if err != nil {
		return nil, fmt.Errorf("list partitions of %s: %w", name, err)
	}
	defer rows.Close()
	for rows.Next() {
		var p ClickHousePartition
		if err := rows.Scan(&p.Partition, &p.Parts, &p.Rows, &p.SizeBytes); err != nil {
			return nil, fmt.Errorf("scan partition of %s: %w", name, err)
		}
		detail.Partitions = append(detail.Partitions, p)
	}
	return detail, rows.Err()
}

// ClickHouseSchemaVersion returns the applied version, or an error when
// ClickHouse is not configured or unreachable.
func ClickHouseSchemaVersion(ctx context.Context) (int64, error) {
	if err := PingClickHouse(ctx); err != nil {
		return 0, err
	}
	status, err := GetMigrationStatus(ctx, ClickHouse)
	if err != nil {
		return 0, err
	}
	return status.Current, nil
}
