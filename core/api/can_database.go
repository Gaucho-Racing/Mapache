package api

import (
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

func ListCANBuses(c *gin.Context) {
	buses, err := service.ListCANBuses(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, buses, err)
}

func GetOBDPlan(c *gin.Context) {
	plan, err := service.VehicleOBDPlan(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, plan, err)
}

func CreateCANBus(c *gin.Context) {
	var in service.CANBusInput
	if !bind(c, &in) {
		return
	}
	buses, err := service.CreateCANBus(actor(c), c.Param("org"), c.Param("vehicle"), in)
	respond(c, http.StatusCreated, buses, err)
}

func RenameCANBus(c *gin.Context) {
	var in service.CANBusInput
	if !bind(c, &in) {
		return
	}
	buses, err := service.RenameCANBus(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("bus"), in)
	respond(c, http.StatusOK, buses, err)
}

func DeleteCANBus(c *gin.Context) {
	buses, err := service.DeleteCANBus(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("bus"))
	respond(c, http.StatusOK, buses, err)
}

func AssignCANVersion(c *gin.Context) {
	var in service.CANAssignmentInput
	if !bind(c, &in) {
		return
	}
	buses, err := service.AssignCANVersion(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("bus"), in)
	respond(c, http.StatusCreated, buses, err)
}

func RemoveCANAssignment(c *gin.Context) {
	buses, err := service.RemoveCANAssignment(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("bus"), c.Param("assignment"))
	respond(c, http.StatusOK, buses, err)
}
