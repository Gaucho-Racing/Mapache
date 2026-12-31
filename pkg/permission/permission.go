// Package permission is the catalog of permissions a role can grant. Roles
// store these keys; the database never validates them, core does.
package permission

type Permission string

const (
	OrgUpdate        Permission = "org.update"
	OrgDelete        Permission = "org.delete"
	RolesManage      Permission = "roles.manage"
	MembersManage    Permission = "members.manage"
	MembersInvite    Permission = "members.invite"
	VehiclesManage   Permission = "vehicles.manage"
	DevicesManage    Permission = "devices.manage"
	SessionsManage   Permission = "sessions.manage"
	CANManage        Permission = "can.manage"
	CANReview        Permission = "can.review"
	CANBypass        Permission = "can.bypass"
	DashboardsCreate Permission = "dashboards.create"
	DashboardsManage Permission = "dashboards.manage"
)

type Definition struct {
	Key         Permission `json:"key"`
	Label       string     `json:"label"`
	Description string     `json:"description"`
}

var Catalog = []Definition{
	{OrgUpdate, "Edit organization", "Change the organization's name, slug and logo"},
	{OrgDelete, "Delete organization", "Delete the organization and everything in it"},
	{RolesManage, "Manage roles", "Create, edit and delete roles"},
	{MembersManage, "Manage members", "Change members' roles and remove members"},
	{MembersInvite, "Invite members", "Invite people and revoke pending invites"},
	{VehiclesManage, "Manage vehicles", "Add, edit and archive vehicles"},
	{DevicesManage, "Manage devices", "Add and disable devices, connect them to vehicles and manage their upload keys"},
	{SessionsManage, "Manage sessions", "Create, rename, trim, split, merge and remove sessions, and change how they are detected"},
	{CANManage, "Manage CAN Databases", "Create CAN Databases, propose and merge new versions, and choose which version each vehicle decodes with"},
	{CANReview, "Review CAN Database changes", "Approve or request changes on proposed CAN Database versions"},
	{CANBypass, "Bypass CAN review rules", "Merge proposals that have not met their review rules, and change those rules"},
	{DashboardsCreate, "Create dashboards", "Create, duplicate and edit dashboards, except ones restricted to other people"},
	{DashboardsManage, "Manage dashboards", "Edit, rename and archive any dashboard, including restricted ones, and choose who can edit them"},
}

func Valid(key string) bool {
	for _, d := range Catalog {
		if string(d.Key) == key {
			return true
		}
	}
	return false
}

func All() []Permission {
	all := make([]Permission, len(Catalog))
	for i, d := range Catalog {
		all[i] = d.Key
	}
	return all
}
