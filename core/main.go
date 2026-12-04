package main

import (
	"github.com/gaucho-racing/mapache/core/api"
	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	api.Run()
}
