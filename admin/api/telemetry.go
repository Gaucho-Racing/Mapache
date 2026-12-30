package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gin-gonic/gin"
)

// ingestView carries ClickHouse-backed data into pages that still render
// without it, with the reason it is missing.
type ingestView struct {
	Streams []service.Stream
	Totals  service.IngestTotals
	Error   string
}

func loadIngest(ctx context.Context, f service.IngestFilter) ingestView {
	streams, totals, err := service.ListStreams(ctx, f)
	return ingestView{Streams: streams, Totals: totals, Error: clickHouseProblem(err)}
}

func clickHouseProblem(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, service.ErrNotConfigured):
		return "ClickHouse is not configured. Set CLICKHOUSE_URL to see ingest activity."
	default:
		return "Could not reach ClickHouse: " + err.Error()
	}
}

func Vehicles(c *gin.Context) {
	ctx := c.Request.Context()
	filter := service.VehicleFilter{Query: strings.TrimSpace(c.Query("q")), OrgID: c.Query("org"), Status: c.Query("status")}
	page := pageNumber(c)
	vehicles, more, err := service.ListVehicles(ctx, filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "vehicles", gin.H{
		"Title": "Vehicles", "Nav": "vehicles", "Filter": filter, "Orgs": orgs, "Statuses": service.VehicleStatuses,
		"Vehicles": vehicles, "PrevURL": prev, "NextURL": next,
	})
}

func Vehicle(c *gin.Context) {
	ctx := c.Request.Context()
	vehicle, err := service.GetVehicle(ctx, c.Param("vehicleID"))
	if err != nil {
		renderError(c, err)
		return
	}
	connections, err := service.ListVehicleConnections(ctx, vehicle.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	videos, _, err := service.ListVideos(ctx, service.VideoFilter{VehicleID: vehicle.ID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	buses, err := service.ListVehicleCANBuses(ctx, vehicle.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	assignments, err := service.ListVehicleCANAssignments(ctx, vehicle.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	data := gin.H{
		"Title": vehicle.Name, "Nav": "vehicles", "Vehicle": vehicle, "Connections": connections, "Videos": videos,
		"Buses": buses, "Assignments": assignments,
		"Ingest": loadIngest(ctx, service.IngestFilter{OrgID: vehicle.OrgID, VehicleID: vehicle.ID, Range: "24h"}),
	}
	if summary, err := service.GetSignalSummary(ctx, vehicle.OrgID, vehicle.ID); err == nil {
		data["Signals"] = summary
	}
	if summary, err := service.GetFrameSummary(ctx, vehicle.OrgID, vehicle.ID); err == nil {
		data["Frames"] = summary
	}
	render(c, http.StatusOK, "vehicle", data)
}

func Devices(c *gin.Context) {
	ctx := c.Request.Context()
	filter := service.DeviceFilter{
		Query: strings.TrimSpace(c.Query("q")), Kind: c.Query("kind"), OrgID: c.Query("org"), Status: c.Query("status"),
	}
	page := pageNumber(c)
	devices, more, err := service.ListDevices(ctx, filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "devices", gin.H{
		"Title": "Devices", "Nav": "devices", "Filter": filter, "Orgs": orgs, "Kinds": service.DeviceKinds,
		"Statuses": service.DeviceStatuses, "Devices": devices, "PrevURL": prev, "NextURL": next,
	})
}

func Videos(c *gin.Context) {
	ctx := c.Request.Context()
	filter := service.VideoFilter{
		OrgID: c.Query("org"), VehicleID: strings.TrimSpace(c.Query("vehicle")),
		DeviceID: strings.TrimSpace(c.Query("device")), Status: c.Query("status"),
	}
	page := pageNumber(c)
	videos, more, err := service.ListVideos(ctx, filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	stats, err := service.GetTranscodeStats(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "videos", gin.H{
		"Title": "Videos", "Nav": "videos", "Filter": filter, "Orgs": orgs, "Statuses": service.VideoStatuses,
		"Videos": videos, "Transcode": stats, "PrevURL": prev, "NextURL": next,
	})
}

func Video(c *gin.Context) {
	ctx := c.Request.Context()
	video, err := service.GetVideo(ctx, c.Param("videoID"))
	if err != nil {
		renderError(c, err)
		return
	}
	segments, err := service.ListVideoSegments(ctx, video.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	renditions, err := service.ListVideoRenditions(ctx, video.ID)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "video", gin.H{
		"Title": video.ID, "Nav": "videos", "Video": video, "Segments": segments, "Renditions": renditions,
	})
}

func Ingest(c *gin.Context) {
	ctx := c.Request.Context()
	filter := service.IngestFilter{
		OrgID: c.Query("org"), VehicleID: strings.TrimSpace(c.Query("vehicle")), DeviceID: strings.TrimSpace(c.Query("device")),
		Transport: c.Query("transport"), Kind: c.Query("kind"), Range: c.DefaultQuery("range", "24h"),
	}
	orgs, err := service.ListOrgChoices(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	page := pageNumber(c)
	data := gin.H{
		"Title": "Ingest", "Nav": "ingest", "Filter": filter, "Orgs": orgs, "Ranges": service.ActivityRanges,
		"Transports": service.Transports, "Kinds": service.ProblemKinds, "Ingest": loadIngest(ctx, filter),
	}
	problems, more, err := service.ListProblems(ctx, filter, page)
	if err == nil {
		data["Problems"] = problems
		data["PrevURL"], data["NextURL"] = pagerURLs(c, page, more)
	}
	render(c, http.StatusOK, "ingest", data)
}
