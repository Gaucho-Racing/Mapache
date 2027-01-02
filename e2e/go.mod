module github.com/gaucho-racing/mapache/e2e

go 1.27.0

require (
	github.com/coder/websocket v1.8.17
	github.com/eclipse/paho.golang v0.24.0
	github.com/gaucho-racing/mapache/simulator v0.0.0
	github.com/jackc/pgx/v5 v5.13.0
	github.com/twmb/franz-go v1.22.4
)

require (
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/puddle/v2 v2.2.3 // indirect
	github.com/klauspost/compress v1.21.0 // indirect
	github.com/pierrec/lz4/v4 v4.1.34 // indirect
	github.com/stretchr/testify v1.12.1 // indirect
	github.com/twmb/franz-go/pkg/kmsg v1.15.2 // indirect
	go.yaml.in/yaml/v3 v3.0.6 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.45.0 // indirect
)

replace github.com/gaucho-racing/mapache/simulator => ../simulator
