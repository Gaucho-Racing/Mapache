package signal

import "strings"

// UniversalPrefix is reserved for universal signals. They are never stored:
// each vehicle maps them to one of its own signals, resolved at read time.
const UniversalPrefix = "mapache."

type Universal struct {
	Name        string `json:"name"`
	Label       string `json:"label"`
	Unit        string `json:"unit"`
	Description string `json:"description"`
	Default     string `json:"default"`
}

const (
	Latitude  = "mapache.location.latitude"
	Longitude = "mapache.location.longitude"
	Altitude  = "mapache.location.altitude"
	Heading   = "mapache.location.heading"
	Speed     = "mapache.speed"
)

var UniversalCatalog = []Universal{
	{Latitude, "Latitude", "°", "WGS 84 latitude", "phone.gps.latitude"},
	{Longitude, "Longitude", "°", "WGS 84 longitude", "phone.gps.longitude"},
	{Altitude, "Altitude", "m", "Height above sea level", "phone.gps.altitude"},
	{Heading, "Heading", "°", "Direction of travel, clockwise from true north", "phone.gps.course"},
	{Speed, "Speed", "m/s", "Ground speed", "phone.gps.speed"},
}

func LookupUniversal(name string) (Universal, bool) {
	for _, u := range UniversalCatalog {
		if u.Name == name {
			return u, true
		}
	}
	return Universal{}, false
}

func IsUniversal(name string) bool {
	return strings.HasPrefix(name, UniversalPrefix)
}
