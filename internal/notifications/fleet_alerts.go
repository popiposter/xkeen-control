package notifications

import (
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const fleetAlertLimit = 8
const fleetAlertDays = 7

var fleetReleaseVersion = regexp.MustCompile(`^[0-9]{1,6}\.[0-9]{1,6}\.[0-9]{1,6}$`)

// FleetAlert is the closed Mini App projection of a panel event.
type FleetAlert struct {
	At                  int64                   `json:"at"`
	Kind                string                  `json:"kind"`
	State               string                  `json:"state,omitempty"`
	Version             string                  `json:"version,omitempty"`
	SubscriptionsFailed int                     `json:"subscriptionsFailed,omitempty"`
	Valid               int                     `json:"valid,omitempty"`
	Report              *fleetMaintenanceReport `json:"report,omitempty"`
}

// The relay expands these wire keys before storing or displaying the report.
// The short keys leave room for a full pool and ranking in the same heartbeat.
type fleetMaintenanceReport struct {
	StartedAt            int64                  `json:"s,omitempty"`
	SubscriptionsOff     bool                   `json:"off"`
	Subscriptions        int                    `json:"n"`
	SubscriptionsUpdated int                    `json:"u"`
	Review               string                 `json:"r"`
	Eligible             int                    `json:"e"`
	Answered             int                    `json:"a"`
	SpeedTested          int                    `json:"m"`
	Decision             string                 `json:"d"`
	Applied              string                 `json:"p"`
	Geodata              string                 `json:"g"`
	Pool                 []fleetMaintenanceNode `json:"l"`
}

type fleetMaintenanceNode struct {
	Name        string `json:"n,omitempty"`
	CountryCode string `json:"c,omitempty"`
	RTTMS       int64  `json:"r,omitempty"`
	DownKbps    int64  `json:"d,omitempty"`
	UpKbps      int64  `json:"u,omitempty"`
}

type fleetAlertPair struct {
	routerID, agentID string
	operatorID        int64
}

func alertPair(value fleetAuthority) fleetAlertPair {
	agent, _, _ := strings.Cut(value.BotToken, ":")
	return fleetAlertPair{routerID: value.RouterID, agentID: agent, operatorID: value.OperatorBotID}
}

func (s *Service) recordFleetAlert(event FleetAlert) {
	if event.Kind == "" || event.At <= 0 {
		return
	}
	value, ok := readFleetAuthority(s.fleetAuthorityPath)
	if !ok || !value.AllowAlerts {
		return
	}
	pair := alertPair(value)
	s.alertMu.Lock()
	defer s.alertMu.Unlock()
	if s.alertPair != pair {
		s.alerts = nil
		s.alertPair = pair
	}
	s.pruneFleetAlerts(time.Now())
	for _, prior := range s.alerts {
		if prior.Kind == event.Kind && (event.Kind == "release" && prior.Version == event.Version ||
			event.Kind != "release" && prior.At == event.At) {
			return
		}
	}
	s.alerts = append(s.alerts, event)
	sort.SliceStable(s.alerts, func(i, j int) bool { return s.alerts[i].At > s.alerts[j].At })
	if len(s.alerts) > fleetAlertLimit {
		s.alerts = s.alerts[:fleetAlertLimit]
	}
}

func (s *Service) pruneFleetAlerts(now time.Time) {
	cutoff := now.Add(-fleetAlertDays * 24 * time.Hour).Unix()
	s.alerts = slices.DeleteFunc(s.alerts, func(event FleetAlert) bool { return event.At < cutoff })
}

func (s *Service) fleetAlerts(value fleetAuthority) []FleetAlert {
	s.alertMu.Lock()
	defer s.alertMu.Unlock()
	if !value.AllowAlerts || s.alertPair != alertPair(value) {
		return nil
	}
	s.pruneFleetAlerts(time.Now())
	return slices.Clone(s.alerts)
}
