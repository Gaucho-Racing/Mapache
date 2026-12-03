package main

import (
	"github.com/gaucho-racing/mapache/auth/api"
	"github.com/gaucho-racing/mapache/auth/config"
	"github.com/gaucho-racing/mapache/auth/database"
	"github.com/gaucho-racing/mapache/auth/service"
)

func main() {
	config.Verify()
	config.PrintStartupBanner()
	database.Init()
	service.InitializeKeys()
	api.Run()
}
