package main

import (
	"github.com/gaucho-racing/mapache/admin/api"
	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/database"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	database.InitClickHouse()
	api.Run()
}
