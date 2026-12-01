package nodes

import (
	"net/url"
	"strings"
)

// ReportIdentity contains only the optional presentation fields used outside
// the router. The map key used by ReportIdentities stays local.
type ReportIdentity struct {
	Name        string
	CountryCode string
}

func (m *Manager) ReportIdentities(tags []string) (map[string]ReportIdentity, error) {
	registry, err := m.current()
	if err != nil {
		return nil, err
	}
	return registry.reportIdentities(tags), nil
}

func (r Registry) reportIdentities(tags []string) map[string]ReportIdentity {
	requested := make(map[string]bool, len(tags))
	for _, tag := range tags {
		requested[tag] = true
	}
	result := make(map[string]ReportIdentity, len(tags))
	subscriptionValues := reportSubscriptionValues(r.Subscriptions)
	for _, node := range r.Nodes {
		if !requested[node.OutboundTag] {
			continue
		}
		profile := node.VLESS
		name := reportDisplayName(node.Name, displayAddress(profile.Host, profile.Port))
		if containsReportPrivateValue(name, node.ID, r.Nodes, subscriptionValues) {
			name = ""
		}
		hint, found := inferCountry(name, profile.Host)
		identity := ReportIdentity{Name: name, CountryCode: hint.code}
		if !found {
			words := hintWords(name)
			if words["ams"] || words["amsterdam"] {
				identity.CountryCode = "NL"
			}
		}
		result[node.OutboundTag] = identity
	}
	return result
}

func containsReportPrivateValue(name, ownerID string, registry []Node, subscriptions []string) bool {
	if name == "" {
		return false
	}
	name = strings.ToLower(name)
	for _, value := range subscriptions {
		if strings.Contains(name, value) {
			return true
		}
	}
	for _, node := range registry {
		profile := node.VLESS
		if profile.ShortID != "" && strings.Contains(name, strings.ToLower(profile.ShortID)) {
			return true
		}
		for _, secret := range []string{node.ID, node.OutboundTag, profile.Host, profile.ServerName, profile.HostHeader,
			profile.Authority, profile.UUID, profile.PublicKey, profile.Path, profile.SpiderX, profile.ServiceName} {
			secret = strings.ToLower(strings.TrimSpace(secret))
			if secret != "" && secret != "/" && (len(secret) >= 4 || node.ID == ownerID) && strings.Contains(name, secret) {
				return true
			}
		}
	}
	return false
}

func reportSubscriptionValues(subscriptions []Subscription) []string {
	var values []string
	for _, subscription := range subscriptions {
		for _, source := range []string{subscription.URL, subscription.FallbackURL} {
			parsed, err := url.Parse(source)
			if err != nil || parsed.Hostname() == "" {
				continue
			}
			values = append(values, strings.ToLower(parsed.Hostname()))
			for _, segment := range strings.Split(parsed.Path, "/") {
				if len(segment) >= 4 {
					values = append(values, strings.ToLower(segment))
				}
			}
			for _, queryValues := range parsed.Query() {
				for _, value := range queryValues {
					if value != "" {
						values = append(values, strings.ToLower(value))
					}
				}
			}
		}
	}
	return values
}
