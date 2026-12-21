package main

import (
	"github.com/gaucho-racing/mapache/ingest/api"
	"github.com/gaucho-racing/mapache/ingest/config"
	"github.com/gaucho-racing/mapache/ingest/database"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitValkey()
	api.Run()
}
