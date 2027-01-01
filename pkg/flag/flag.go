// Package flag is the catalog of feature flags. Admin turns them on for
// everyone, for people by email or for organizations; services and the web
// app only ever check keys from this catalog.
package flag

type Flag string

const (
	WebDebug Flag = "web.debug"
)

type Definition struct {
	Key         Flag   `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

var Catalog = []Definition{
	{WebDebug, "Web debug pages", "Shows work-in-progress pages in the web app, marked with a Debug badge"},
}

func Lookup(key string) (Definition, bool) {
	for _, d := range Catalog {
		if string(d.Key) == key {
			return d, true
		}
	}
	return Definition{}, false
}
