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
	GPSLatitude  = "mapache.gps.latitude"
	GPSLongitude = "mapache.gps.longitude"
	GPSAltitude  = "mapache.gps.altitude"
	GPSSpeed     = "mapache.gps.speed"
	GPSHeading   = "mapache.gps.heading"
	GPSAccuracy  = "mapache.gps.accuracy"
)

var UniversalCatalog = []Universal{
	{GPSLatitude, "Latitude", "°", "WGS 84 latitude", "phone.gps.latitude"},
	{GPSLongitude, "Longitude", "°", "WGS 84 longitude", "phone.gps.longitude"},
	{GPSAltitude, "Altitude", "m", "Height above sea level", "phone.gps.altitude"},
	{GPSSpeed, "Speed", "m/s", "Ground speed", "phone.gps.speed"},
	{GPSHeading, "Heading", "°", "Direction of travel, clockwise from true north", "phone.gps.course"},
	{GPSAccuracy, "Position accuracy", "m", "Horizontal accuracy radius of the position", "phone.gps.accuracy"},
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
