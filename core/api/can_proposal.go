package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gaucho-racing/mapache/core/service"
	"github.com/gin-gonic/gin"
)

// maxDBCRequestBytes leaves room for a 10 MB file encoded as base64 in JSON.
const maxDBCRequestBytes = service.MaxDBCBytes/3*4 + 64<<10

func GetOrgCANReviewRules(c *gin.Context) {
	rules, err := service.GetOrgCANReviewRules(actor(c), c.Param("org"))
	respond(c, http.StatusOK, rules, err)
}

func SetOrgCANReviewRules(c *gin.Context) {
	var in service.CANReviewRulesInput
	if !bind(c, &in) {
		return
	}
	rules, err := service.SetOrgCANReviewRules(actor(c), c.Param("org"), in)
	respond(c, http.StatusOK, rules, err)
}

func SetCANDatabaseReviewRules(c *gin.Context) {
	var in service.CANReviewRulesInput
	if !bind(c, &in) {
		return
	}
	rules, err := service.SetCANDatabaseReviewRules(actor(c), c.Param("org"), c.Param("database"), in)
	respond(c, http.StatusOK, rules, err)
}

func ClearCANDatabaseReviewRules(c *gin.Context) {
	rules, err := service.ClearCANDatabaseReviewRules(actor(c), c.Param("org"), c.Param("database"))
	respond(c, http.StatusOK, rules, err)
}

func ListCANProposals(c *gin.Context) {
	proposals, err := service.ListCANProposals(actor(c), c.Param("org"), c.Param("database"), c.Query("status"))
	respond(c, http.StatusOK, proposals, err)
}

func CreateCANProposal(c *gin.Context) {
	var in service.CANProposalInput
	if !bindDBC(c, &in) {
		return
	}
	p, err := service.CreateCANProposal(actor(c), c.Param("org"), c.Param("database"), in)
	respond(c, http.StatusCreated, p, err)
}

func GetCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	p, err := service.GetCANProposal(actor(c), c.Param("org"), c.Param("database"), number)
	respond(c, http.StatusOK, p, err)
}

func UpdateCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	var in service.CANProposalUpdate
	if !bind(c, &in) {
		return
	}
	p, err := service.UpdateCANProposal(actor(c), c.Param("org"), c.Param("database"), number, in)
	respond(c, http.StatusOK, p, err)
}

func AddCANRevision(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	var in service.CANRevisionInput
	if !bindDBC(c, &in) {
		return
	}
	p, err := service.AddCANRevision(actor(c), c.Param("org"), c.Param("database"), number, in)
	respond(c, http.StatusCreated, p, err)
}

func GetCANRevision(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	r, err := service.GetCANRevision(actor(c), c.Param("org"), c.Param("database"), number, c.Param("revision"))
	respond(c, http.StatusOK, r, err)
}

func GetCANRevisionFile(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	f, err := service.GetCANRevisionFile(actor(c), c.Param("org"), c.Param("database"), number, c.Param("revision"))
	respond(c, http.StatusOK, f, err)
}

func ReviewCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	var in service.CANReviewInput
	if !bind(c, &in) {
		return
	}
	p, err := service.ReviewCANProposal(actor(c), c.Param("org"), c.Param("database"), number, in)
	respond(c, http.StatusCreated, p, err)
}

func MergeCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	var in service.CANMergeInput
	if c.Request.ContentLength != 0 && !bind(c, &in) {
		return
	}
	p, err := service.MergeCANProposal(actor(c), c.Param("org"), c.Param("database"), number, in)
	respond(c, http.StatusOK, p, err)
}

func CloseCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	p, err := service.CloseCANProposal(actor(c), c.Param("org"), c.Param("database"), number)
	respond(c, http.StatusOK, p, err)
}

func ReopenCANProposal(c *gin.Context) {
	number, ok := proposalNumber(c)
	if !ok {
		return
	}
	p, err := service.ReopenCANProposal(actor(c), c.Param("org"), c.Param("database"), number)
	respond(c, http.StatusOK, p, err)
}

func proposalNumber(c *gin.Context) (int, bool) {
	n, err := strconv.Atoi(c.Param("proposal"))
	if err != nil || n < 1 {
		c.JSON(http.StatusNotFound, gin.H{"message": service.ErrNotFound.Error()})
		return 0, false
	}
	return n, true
}

// bindDBC binds a JSON body carrying a base64 DBC file, refusing bodies too
// large to hold one under the size limit.
func bindDBC(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDBCRequestBytes)
	if err := c.ShouldBindJSON(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": service.ErrDBCTooLarge.Error()})
			return false
		}
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return false
	}
	return true
}
