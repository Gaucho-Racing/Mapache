package api

import (
	"errors"
	"io"
	"net/http"

	"github.com/gaucho-racing/mapache/core/service"
	"github.com/gin-gonic/gin"
)

func ListCANDatabases(c *gin.Context) {
	databases, err := service.ListCANDatabases(actor(c), c.Param("org"))
	respond(c, http.StatusOK, databases, err)
}

func CreateCANDatabase(c *gin.Context) {
	var in service.CANDatabaseInput
	if !bind(c, &in) {
		return
	}
	d, err := service.CreateCANDatabase(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, d, err)
}

func GetCANDatabase(c *gin.Context) {
	d, err := service.GetCANDatabase(actor(c), c.Param("org"), c.Param("database"))
	respond(c, http.StatusOK, d, err)
}

func UpdateCANDatabase(c *gin.Context) {
	var in service.CANDatabaseInput
	if !bind(c, &in) {
		return
	}
	d, err := service.UpdateCANDatabase(actor(c), c.Param("org"), c.Param("database"), in)
	respond(c, http.StatusOK, d, err)
}

func DeleteCANDatabase(c *gin.Context) {
	err := service.DeleteCANDatabase(actor(c), c.Param("org"), c.Param("database"))
	respond(c, http.StatusNoContent, nil, err)
}

// CreateCANVersion takes the DBC file as the raw request body, with its name
// and an optional note in the query.
func CreateCANVersion(c *gin.Context) {
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, service.MaxDBCBytes))
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"message": "DBC files must be at most 10 MB"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"message": "invalid request body"})
		return
	}
	v, err := service.CreateCANVersion(actor(c), c.Param("org"), c.Param("database"), c.Query("filename"), c.Query("note"), body)
	respond(c, http.StatusCreated, v, err)
}

func GetCANVersion(c *gin.Context) {
	v, err := service.GetCANVersion(actor(c), c.Param("org"), c.Param("database"), c.Param("version"))
	respond(c, http.StatusOK, v, err)
}

func GetCANVersionFile(c *gin.Context) {
	f, err := service.GetCANVersionFile(actor(c), c.Param("org"), c.Param("database"), c.Param("version"))
	respond(c, http.StatusOK, f, err)
}

func DeleteCANVersion(c *gin.Context) {
	err := service.DeleteCANVersion(actor(c), c.Param("org"), c.Param("database"), c.Param("version"))
	respond(c, http.StatusNoContent, nil, err)
}

func ListCANAssignments(c *gin.Context) {
	assignments, err := service.ListCANAssignments(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, assignments, err)
}

func AssignCANVersion(c *gin.Context) {
	var in service.CANAssignmentInput
	if !bind(c, &in) {
		return
	}
	assignments, err := service.AssignCANVersion(actor(c), c.Param("org"), c.Param("vehicle"), in)
	respond(c, http.StatusCreated, assignments, err)
}

func RemoveCANAssignment(c *gin.Context) {
	assignments, err := service.RemoveCANAssignment(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("assignment"))
	respond(c, http.StatusOK, assignments, err)
}
