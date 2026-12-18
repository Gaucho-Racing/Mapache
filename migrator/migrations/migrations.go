package migrations

import (
	"embed"
	"io/fs"
)

//go:embed postgres/*.sql
var postgres embed.FS

//go:embed clickhouse/*.sql
var clickhouse embed.FS

func Postgres() fs.FS {
	return sub(postgres, "postgres")
}

func ClickHouse() fs.FS {
	return sub(clickhouse, "clickhouse")
}

func sub(fsys embed.FS, dir string) fs.FS {
	s, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return s
}
