//go:build devsim

package api

import (
	"errors"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/gaucho-racing/mapache/admin/config"
	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/simulator/sim"
	"github.com/gin-gonic/gin"
)

func simulatorEnabled() bool { return config.Env == "DEV" && currentBuild().Env == "development" }

func registerSimulator(r *gin.RouterGroup) {
	if !simulatorEnabled() {
		return
	}
	s := service.NewSimulator(os.Getenv("ADMIN_SIMULATOR_COMPOSE") == "true")
	group := r.Group("/simulator", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	page := func(c *gin.Context, status int, message string) {
		render(c, status, "simulator", gin.H{
			"Title": "Vehicle simulator", "Nav": "simulator", "Run": s.Status(), "Problem": message,
			"Rates": []int{1, 2, 5, 10, 20, 25, 50},
		})
	}
	group.GET("", func(c *gin.Context) { page(c, http.StatusOK, "") })
	group.GET("/status", func(c *gin.Context) {
		run := s.Status()
		c.JSON(http.StatusOK, gin.H{
			"id": run.ID, "phase": run.Phase, "active": run.Active(),
			"readings": formatNumber(run.Readings), "elapsed": run.Elapsed(),
		})
	})
	group.GET("/report", func(c *gin.Context) {
		run := s.Status()
		if run.Report == nil || run.ID != c.Query("id") {
			c.Status(http.StatusNotFound)
			return
		}
		c.Header("Content-Disposition", "attachment; filename=mapache-checks.json")
		c.JSON(http.StatusOK, run.Report)
	})
	group.POST("/check", func(c *gin.Context) {
		if err := s.StartChecks(); err != nil {
			page(c, http.StatusConflict, err.Error())
			return
		}
		c.Redirect(http.StatusSeeOther, link("/simulator"))
	})
	group.POST("/start", func(c *gin.Context) {
		o, err := simulationOptions(c)
		if err == nil {
			err = s.Start(o)
		}
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, service.ErrSimulationActive) {
				status = http.StatusConflict
			}
			page(c, status, err.Error())
			return
		}
		c.Redirect(http.StatusSeeOther, link("/simulator"))
	})
	group.POST("/stop", func(c *gin.Context) {
		if !s.Stop(c.PostForm("id")) {
			page(c, http.StatusConflict, "This simulation is no longer running.")
			return
		}
		c.Redirect(http.StatusSeeOther, link("/simulator"))
	})
}

func simulationOptions(c *gin.Context) (sim.Options, error) {
	o := sim.Options{Scenario: c.PostForm("scenario")}
	var err error
	if o.Hz, err = strconv.Atoi(c.PostForm("hz")); err != nil {
		return o, errors.New("Choose a sample rate.")
	}
	if o.Duration, err = time.ParseDuration(c.PostForm("duration")); err != nil {
		return o, errors.New("Enter a duration such as 30s, 10m or 1h.")
	}
	switch c.PostForm("mode") {
	case "live":
	case "history":
		if o.Days, err = strconv.Atoi(c.PostForm("days")); err != nil || o.Days < 1 || o.Days > 7 {
			return o, errors.New("Choose between 1 and 7 days of history.")
		}
		if o.Offset, err = time.ParseDuration(c.DefaultPostForm("offset", "0s")); err != nil {
			return o, errors.New("Enter an offset such as 0m or 1h.")
		}
	default:
		return o, errors.New("Choose live streaming or historical upload.")
	}
	return o, nil
}
