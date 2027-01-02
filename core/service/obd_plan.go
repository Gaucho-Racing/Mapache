package service

import (
	"fmt"
	"strings"

	"github.com/gaucho-racing/mapache/pkg/dbc"
)

// OBDPlan is what to ask a vehicle over its diagnostic port so that its
// current CAN Databases can decode the answers.
type OBDPlan struct {
	Databases []OBDPlanDatabase `json:"databases"`
	Requests  []OBDPlanRequest  `json:"requests"`
}

type OBDPlanDatabase struct {
	Bus       int    `json:"bus"`
	BusName   string `json:"bus_name"`
	Name      string `json:"name"`
	VersionID string `json:"version_id"`
	Version   int    `json:"version"`
	Requests  int    `json:"request_count"`
}

// OBDPlanRequest carries the bus whose CAN Database decodes the answer, for
// the uploaded frame to name.
type OBDPlanRequest struct {
	Bus int `json:"bus"`
	dbc.OBDRequest
}

// VehicleOBDPlan merges the requests of every bus's current CAN Database. Two
// databases describing the same answer leave it to the lower bus number.
func VehicleOBDPlan(actor Actor, orgID, vehicleID string) (*OBDPlan, error) {
	buses, err := ListCANBuses(actor, orgID, vehicleID)
	if err != nil {
		return nil, err
	}
	plan := &OBDPlan{Databases: []OBDPlanDatabase{}, Requests: []OBDPlanRequest{}}
	asked := map[string]bool{}
	for _, bus := range buses {
		for _, a := range bus.Assignments {
			if a.State != "current" {
				continue
			}
			requests, err := versionOBDRequests(orgID, a.VersionID)
			if err != nil {
				return nil, err
			}
			added := 0
			for _, r := range requests {
				key := obdRequestKey(r)
				if asked[key] {
					continue
				}
				asked[key] = true
				added++
				plan.Requests = append(plan.Requests, OBDPlanRequest{Bus: bus.Number, OBDRequest: r})
			}
			if added > 0 {
				plan.Databases = append(plan.Databases, OBDPlanDatabase{
					Bus: bus.Number, BusName: bus.Name, Name: a.Database.Name,
					VersionID: a.VersionID, Version: a.Version.Number, Requests: added,
				})
			}
		}
	}
	return plan, nil
}

func obdRequestKey(r dbc.OBDRequest) string {
	var address string
	if r.TxAddress != nil {
		address = fmt.Sprintf("%02X", *r.TxAddress)
	}
	return strings.Join([]string{fmt.Sprintf("%X", r.TxID), fmt.Sprint(r.Extended), address, r.Data}, "/")
}

func versionOBDRequests(orgID, versionID string) ([]dbc.OBDRequest, error) {
	source, err := CANVersionSource(orgID, versionID)
	if err != nil {
		return nil, err
	}
	parsed, err := dbc.Parse(source)
	if err != nil {
		return nil, fmt.Errorf("parse stored can version %s: %w", versionID, err)
	}
	return parsed.OBDRequests(), nil
}
