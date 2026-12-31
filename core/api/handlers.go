package api

import (
	"net/http"
	"strconv"

	"github.com/gaucho-racing/mapache/core/config"
	"github.com/gaucho-racing/mapache/core/database"
	"github.com/gaucho-racing/mapache/core/service"
	"github.com/gaucho-racing/mapache/pkg/buildinfo"
	"github.com/gaucho-racing/mapache/pkg/dbversion"
	"github.com/gaucho-racing/mapache/pkg/permission"
	"github.com/gin-gonic/gin"
)

// Ping doubles as the readiness probe: it fails until the migrations this
// build needs have been applied.
func Ping(c *gin.Context) {
	sqlDB, err := database.DB.DB()
	if err == nil {
		err = dbversion.Require(c.Request.Context(), sqlDB, config.SchemaVersion)
	}
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"message": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": config.Service.FormattedNameWithVersion() + " is online!", "build": buildinfo.Get()})
}

func ListPermissions(c *gin.Context) {
	c.JSON(http.StatusOK, permission.Catalog)
}

func GetMyProfile(c *gin.Context) {
	user, err := service.GetProfile(actor(c).ID)
	respond(c, http.StatusOK, user, err)
}

func SaveMyProfile(c *gin.Context) {
	var in service.ProfileInput
	if !bind(c, &in) {
		return
	}
	user, err := service.SaveProfile(actor(c), in)
	respond(c, http.StatusOK, user, err)
}

func SaveMyUnits(c *gin.Context) {
	var in service.UnitsInput
	if !bind(c, &in) {
		return
	}
	user, err := service.SaveUnits(actor(c), in)
	respond(c, http.StatusOK, user, err)
}

func GetUser(c *gin.Context) {
	user, err := service.GetUser(actor(c), c.Param("entity"))
	respond(c, http.StatusOK, user, err)
}

func ListOrgs(c *gin.Context) {
	orgs, err := service.ListOrgs(actor(c))
	respond(c, http.StatusOK, orgs, err)
}

func CreateOrg(c *gin.Context) {
	var in service.OrgInput
	if !bind(c, &in) {
		return
	}
	org, err := service.CreateOrg(actor(c), in)
	respond(c, http.StatusCreated, org, err)
}

func GetOrg(c *gin.Context) {
	org, err := service.GetOrg(actor(c), c.Param("org"))
	respond(c, http.StatusOK, org, err)
}

func UpdateOrg(c *gin.Context) {
	var in service.OrgInput
	if !bind(c, &in) {
		return
	}
	org, err := service.UpdateOrg(actor(c), c.Param("org"), in)
	respond(c, http.StatusOK, org, err)
}

func DeleteOrg(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.DeleteOrg(actor(c), c.Param("org")))
}

func MyPermissions(c *gin.Context) {
	perms, err := service.MyPermissions(actor(c), c.Param("org"))
	respond(c, http.StatusOK, perms, err)
}

func ListRoles(c *gin.Context) {
	roles, err := service.ListRoles(actor(c), c.Param("org"))
	respond(c, http.StatusOK, roles, err)
}

func CreateRole(c *gin.Context) {
	var in service.RoleInput
	if !bind(c, &in) {
		return
	}
	role, err := service.CreateRole(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, role, err)
}

func UpdateRole(c *gin.Context) {
	var in service.RoleInput
	if !bind(c, &in) {
		return
	}
	role, err := service.UpdateRole(actor(c), c.Param("org"), c.Param("role"), in)
	respond(c, http.StatusOK, role, err)
}

func DeleteRole(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.DeleteRole(actor(c), c.Param("org"), c.Param("role")))
}

func ListMembers(c *gin.Context) {
	members, err := service.ListMembers(actor(c), c.Param("org"))
	respond(c, http.StatusOK, members, err)
}

func SetMemberRoles(c *gin.Context) {
	var in struct {
		RoleIDs []string `json:"role_ids" binding:"required"`
	}
	if !bind(c, &in) {
		return
	}
	member, err := service.SetMemberRoles(actor(c), c.Param("org"), c.Param("entity"), in.RoleIDs)
	respond(c, http.StatusOK, member, err)
}

func RemoveMember(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.RemoveMember(actor(c), c.Param("org"), c.Param("entity")))
}

func ListInvites(c *gin.Context) {
	invites, err := service.ListInvites(actor(c), c.Param("org"))
	respond(c, http.StatusOK, invites, err)
}

func CreateInvite(c *gin.Context) {
	var in service.InviteInput
	if !bind(c, &in) {
		return
	}
	invite, err := service.CreateInvite(c.Request.Context(), actor(c), c.Param("org"), in)
	if err == nil {
		c.Header("Cache-Control", "no-store")
	}
	respond(c, http.StatusCreated, invite, err)
}

func RevokeInvite(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.RevokeInvite(actor(c), c.Param("org"), c.Param("invite")))
}

func ListReceivedInvites(c *gin.Context) {
	invites, err := service.ListReceivedInvites(actor(c))
	respond(c, http.StatusOK, invites, err)
}

func AcceptInvite(c *gin.Context) {
	org, err := service.AcceptInvite(actor(c), c.Param("invite"))
	respond(c, http.StatusOK, org, err)
}

func DeclineInvite(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.DeclineInvite(actor(c), c.Param("invite")))
}

func ListInviteCodes(c *gin.Context) {
	codes, err := service.ListInviteCodes(actor(c), c.Param("org"))
	respond(c, http.StatusOK, codes, err)
}

func CreateInviteCode(c *gin.Context) {
	var in service.InviteCodeInput
	if !bind(c, &in) {
		return
	}
	code, err := service.CreateInviteCode(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, code, err)
}

func RevokeInviteCode(c *gin.Context) {
	respond(c, http.StatusNoContent, nil, service.RevokeInviteCode(actor(c), c.Param("org"), c.Param("code")))
}

type inviteCodeBody struct {
	Code string `json:"code" binding:"required"`
}

func PreviewInviteCode(c *gin.Context) {
	var in inviteCodeBody
	if !bind(c, &in) {
		return
	}
	preview, err := service.PreviewInviteCode(actor(c), in.Code)
	respond(c, http.StatusOK, preview, err)
}

func RedeemInviteCode(c *gin.Context) {
	var in inviteCodeBody
	if !bind(c, &in) {
		return
	}
	org, err := service.RedeemInviteCode(actor(c), in.Code)
	respond(c, http.StatusOK, org, err)
}

func ListVehicles(c *gin.Context) {
	vehicles, err := service.ListVehicles(actor(c), c.Param("org"))
	respond(c, http.StatusOK, vehicles, err)
}

func CreateVehicle(c *gin.Context) {
	var in service.VehicleInput
	if !bind(c, &in) {
		return
	}
	vehicle, err := service.CreateVehicle(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, vehicle, err)
}

func GetVehicle(c *gin.Context) {
	vehicle, err := service.GetVehicle(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, vehicle, err)
}

func UpdateVehicle(c *gin.Context) {
	var in service.VehicleInput
	if !bind(c, &in) {
		return
	}
	vehicle, err := service.UpdateVehicle(actor(c), c.Param("org"), c.Param("vehicle"), in)
	respond(c, http.StatusOK, vehicle, err)
}

func ArchiveVehicle(c *gin.Context) {
	vehicle, err := service.ArchiveVehicle(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, vehicle, err)
}

func UnarchiveVehicle(c *gin.Context) {
	vehicle, err := service.UnarchiveVehicle(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, vehicle, err)
}

func ListDevices(c *gin.Context) {
	devices, err := service.ListDevices(actor(c), c.Param("org"))
	respond(c, http.StatusOK, devices, err)
}

func CreateDevice(c *gin.Context) {
	var in service.DeviceInput
	if !bind(c, &in) {
		return
	}
	device, err := service.CreateDevice(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, device, err)
}

func UpdateDevice(c *gin.Context) {
	var in service.DeviceInput
	if !bind(c, &in) {
		return
	}
	device, err := service.UpdateDevice(actor(c), c.Param("org"), c.Param("device"), in)
	respond(c, http.StatusOK, device, err)
}

func DisableDevice(c *gin.Context) {
	device, err := service.SetDeviceDisabled(actor(c), c.Param("org"), c.Param("device"), true)
	respond(c, http.StatusOK, device, err)
}

func EnableDevice(c *gin.Context) {
	device, err := service.SetDeviceDisabled(actor(c), c.Param("org"), c.Param("device"), false)
	respond(c, http.StatusOK, device, err)
}

func ListVehicleDevices(c *gin.Context) {
	conns, err := service.ListVehicleDevices(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, conns, err)
}

func ConnectDevice(c *gin.Context) {
	connected, err := service.ConnectDevice(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("device"))
	c.Header("Cache-Control", "no-store")
	respond(c, http.StatusCreated, connected, err)
}

func RotateDeviceKey(c *gin.Context) {
	connected, err := service.RotateDeviceKey(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("device"))
	c.Header("Cache-Control", "no-store")
	respond(c, http.StatusOK, connected, err)
}

func DisconnectDevice(c *gin.Context) {
	err := service.DisconnectDevice(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("device"))
	respond(c, http.StatusNoContent, nil, err)
}

func DisconnectAllDevices(c *gin.Context) {
	n, err := service.DisconnectAllDevices(actor(c), c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, gin.H{"disconnected": n}, err)
}

func EnableKafka(c *gin.Context) {
	conn, err := service.EnableKafka(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("device"))
	respond(c, http.StatusOK, conn, err)
}

func DisableKafka(c *gin.Context) {
	conn, err := service.DisableKafka(actor(c), c.Param("org"), c.Param("vehicle"), c.Param("device"))
	respond(c, http.StatusOK, conn, err)
}

// GetKeyConnection is mounted outside /core, so the gateway never routes to it.
// GetMemberAccess lets other services check that an entity is a member of an
// organization and read its permissions there. 404 means not a member.
func GetMemberAccess(c *gin.Context) {
	perms, err := service.MyPermissions(service.Actor{ID: c.Param("entity")}, c.Param("org"))
	respond(c, http.StatusOK, perms, err)
}

func GetInternalVehicle(c *gin.Context) {
	vehicle, err := service.LookupVehicle(c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, vehicle, err)
}

func GetKeyConnection(c *gin.Context) {
	conn, err := service.GetKeyConnection(c.Param("key"))
	respond(c, http.StatusOK, conn, err)
}

func GetVehicleCANSchemas(c *gin.Context) {
	schemas, err := service.VehicleCANSchemas(c.Param("org"), c.Param("vehicle"))
	respond(c, http.StatusOK, schemas, err)
}

func GetCANVersionSource(c *gin.Context) {
	source, err := service.CANVersionSource(c.Param("org"), c.Param("version"))
	respond(c, http.StatusOK, gin.H{"source": source}, err)
}

func ListDashboards(c *gin.Context) {
	dashboards, err := service.ListDashboards(actor(c), c.Param("org"))
	respond(c, http.StatusOK, dashboards, err)
}

func CreateDashboard(c *gin.Context) {
	var in service.DashboardInput
	if !bind(c, &in) {
		return
	}
	dashboard, err := service.CreateDashboard(actor(c), c.Param("org"), in)
	respond(c, http.StatusCreated, dashboard, err)
}

func GetDashboard(c *gin.Context) {
	dashboard, err := service.GetDashboard(actor(c), c.Param("org"), c.Param("dashboard"))
	respond(c, http.StatusOK, dashboard, err)
}

func RenameDashboard(c *gin.Context) {
	var in struct {
		Title *string `json:"title"`
	}
	if !bind(c, &in) {
		return
	}
	dashboard, err := service.RenameDashboard(actor(c), c.Param("org"), c.Param("dashboard"), in.Title)
	respond(c, http.StatusOK, dashboard, err)
}

func ListDashboardVersions(c *gin.Context) {
	versions, err := service.ListDashboardVersions(actor(c), c.Param("org"), c.Param("dashboard"))
	respond(c, http.StatusOK, versions, err)
}

func GetDashboardVersion(c *gin.Context) {
	version, err := strconv.Atoi(c.Param("version"))
	if err != nil || version < 1 {
		respond(c, http.StatusNotFound, nil, service.ErrNotFound)
		return
	}
	dashboard, err := service.GetDashboardVersion(actor(c), c.Param("org"), c.Param("dashboard"), version)
	respond(c, http.StatusOK, dashboard, err)
}

// SaveDashboardVersion answers 201 when the save made a personal copy of a
// template, so the client can switch to the new dashboard ID.
func SaveDashboardVersion(c *gin.Context) {
	var in service.VersionInput
	if !bind(c, &in) {
		return
	}
	dashboard, forked, err := service.SaveDashboardVersion(actor(c), c.Param("org"), c.Param("dashboard"), in)
	status := http.StatusOK
	if forked {
		status = http.StatusCreated
	}
	respond(c, status, dashboard, err)
}

func PublishDashboard(c *gin.Context) {
	var in service.PublishInput
	if c.Request.ContentLength != 0 && !bind(c, &in) {
		return
	}
	template, created, err := service.PublishDashboard(actor(c), c.Param("org"), c.Param("dashboard"), in)
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	respond(c, status, template, err)
}

func ArchiveDashboard(c *gin.Context) {
	dashboard, err := service.SetDashboardArchived(actor(c), c.Param("org"), c.Param("dashboard"), true)
	respond(c, http.StatusOK, dashboard, err)
}

func UnarchiveDashboard(c *gin.Context) {
	dashboard, err := service.SetDashboardArchived(actor(c), c.Param("org"), c.Param("dashboard"), false)
	respond(c, http.StatusOK, dashboard, err)
}
