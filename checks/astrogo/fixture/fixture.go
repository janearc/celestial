// Package fixture describes the fixed comparison cases.
package fixture

import (
	"fmt"
	"os"
)

const (
	Steps        = "6 h"
	RowsPerTable = 5
	DataEnv      = "ASTRO_COMPARISON_DIR"
)

type Site struct {
	Name               string
	Lon, Lat, HeightKM float64
}
type Target struct{ Name, ID string }
type Window struct{ Name, Start, Stop string }
type Case struct {
	Site   Site
	Target Target
	Window Window
}

// The sites are synthetic geodetic coordinates at zero ellipsoidal height.
var Sites = []Site{{"equator", 0, 0, 0}, {"north", 30, 45, 0}, {"south", -120, -30, 0}}
var Targets = []Target{{"sun", "10"}, {"moon", "301"}, {"venus", "299"}}
var Windows = []Window{
	{"november-2024", "2024-11-01 00:00", "2024-11-02 00:00"},
	{"j2000", "2000-01-01 00:00", "2000-01-02 00:00"},
	{"post-leap", "2017-01-01 00:00", "2017-01-02 00:00"},
	{"solstice-2026", "2026-06-21 00:00", "2026-06-22 00:00"},
}

// Cases enumerates the date, site, and target combinations.
func Cases() []Case {
	var cases []Case
	for _, window := range Windows {
		for _, site := range Sites {
			for _, target := range Targets {
				cases = append(cases, Case{site, target, window})
			}
		}
	}
	return cases
}

// TableName names the recorded Horizons table for the case.
func (c Case) TableName() string {
	prefix := c.Window.Name + "-"
	if c.Window.Name == "november-2024" {
		prefix = "" // Retain the names of the original nine tables.
	}
	return prefix + c.Site.Name + "-" + c.Target.Name + ".txt"
}

// DataDir returns the directory containing the recorded inputs.
func DataDir() (string, error) {
	dir := os.Getenv(DataEnv)
	if dir == "" {
		return "", fmt.Errorf("set %s to the comparison data directory", DataEnv)
	}
	return dir, nil
}
