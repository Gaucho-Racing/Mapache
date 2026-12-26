package api

import (
	"net/http"
	"strings"

	"github.com/gaucho-racing/mapache/admin/service"
	"github.com/gaucho-racing/mapache/pkg/jobs"
	"github.com/gaucho-racing/mapache/pkg/model"
	"github.com/gin-gonic/gin"
)

func Jobs(c *gin.Context) {
	ctx := c.Request.Context()
	kinds, err := service.ListJobKinds(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	dead, err := service.ListDeadJobs(ctx)
	if err != nil {
		renderError(c, err)
		return
	}
	recent, _, err := service.ListJobRuns(ctx, service.JobRunFilter{}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "jobs", gin.H{"Title": "Jobs", "Nav": "jobs", "Kinds": kinds, "Dead": dead, "Runs": recent})
}

func JobRuns(c *gin.Context) {
	filter := service.JobRunFilter{
		Kind:   c.Query("kind"),
		Status: c.Query("status"),
		Key:    strings.TrimSpace(c.Query("key")),
		JobID:  strings.TrimSpace(c.Query("job")),
	}
	page := pageNumber(c)
	runs, more, err := service.ListJobRuns(c.Request.Context(), filter, page)
	if err != nil {
		renderError(c, err)
		return
	}
	prev, next := pagerURLs(c, page, more)
	render(c, http.StatusOK, "job_runs", gin.H{
		"Title": "Job runs", "Nav": "jobs", "Filter": filter, "Kinds": jobs.Catalog, "Statuses": service.JobStatuses,
		"Runs": runs, "PrevURL": prev, "NextURL": next,
	})
}

func JobRun(c *gin.Context) {
	ctx := c.Request.Context()
	run, err := service.GetJobRun(ctx, c.Param("runID"))
	if err != nil {
		renderError(c, err)
		return
	}
	attempts, _, err := service.ListJobRuns(ctx, service.JobRunFilter{JobID: run.JobID}, 1)
	if err != nil {
		renderError(c, err)
		return
	}
	render(c, http.StatusOK, "job_run", gin.H{"Title": run.ID, "Nav": "jobs", "Run": run, "Attempts": attempts})
}

func RequeueJob(c *gin.Context) {
	runID := c.Param("runID")
	if err := service.RequeueJob(c.Request.Context(), runID); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionRequeueJob, runID)
	c.Redirect(http.StatusSeeOther, returnTo(c, "/jobs/runs/"+runID))
}

func DiscardJob(c *gin.Context) {
	runID := c.Param("runID")
	if err := service.DiscardJob(c.Request.Context(), runID); err != nil {
		renderError(c, err)
		return
	}
	audit(c, model.AdminActionDiscardJob, runID)
	c.Redirect(http.StatusSeeOther, returnTo(c, "/jobs/runs/"+runID))
}

func scheduleAction(update func(*gin.Context, string) error, action model.AdminAction) gin.HandlerFunc {
	return func(c *gin.Context) {
		kind := c.Param("kind")
		if _, ok := jobs.Lookup(kind); !ok {
			renderError(c, service.ErrNotFound)
			return
		}
		if err := update(c, kind); err != nil {
			renderError(c, err)
			return
		}
		audit(c, action, kind)
		c.Redirect(http.StatusSeeOther, returnTo(c, "/jobs"))
	}
}

var (
	RunJobNow = scheduleAction(func(c *gin.Context, kind string) error { return service.RunScheduleNow(c.Request.Context(), kind) }, model.AdminActionRunJob)
	PauseJob  = scheduleAction(func(c *gin.Context, kind string) error { return service.PauseSchedule(c.Request.Context(), kind) }, model.AdminActionPauseJob)
	ResumeJob = scheduleAction(func(c *gin.Context, kind string) error { return service.ResumeSchedule(c.Request.Context(), kind) }, model.AdminActionResumeJob)
)
