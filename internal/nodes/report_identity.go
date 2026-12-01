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
	subscriptionValues, validSubscriptions := reportSubscriptionValues(r.Subscriptions)
	for _, node := range r.Nodes {
		if !requested[node.OutboundTag] {
			continue
		}
		profile := node.VLESS
		name := reportDisplayName(node.Name, displayAddress(profile.Host, profile.Port))
		if !validSubscriptions || containsReportPrivateValue(name, node.ID, r.Nodes, subscriptionValues) {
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

func reportSubscriptionValues(subscriptions []Subscription) ([]string, bool) {
	var values []string
	collect := func(parts ...string) {
		for _, part := range parts {
			if part != "" {
				values = append(values, strings.ToLower(part))
			}
		}
	}
	for _, subscription := range subscriptions {
		for _, source := range []string{subscription.URL, subscription.FallbackURL} {
			if source == "" {
				continue
			}
			parsed, err := url.Parse(source)
			if err != nil || parsed.Hostname() == "" {
				return nil, false
			}
			query, err := url.ParseQuery(parsed.RawQuery)
			if err != nil {
				return nil, false
			}
			collect(parsed.Hostname(), parsed.Fragment)
			collect(strings.Split(parsed.Path, "/")...)
			for key, queryValues := range query {
				collect(key)
				collect(queryValues...)
			}
			// The decoded form changes '+' to a space. Provider labels may
			// instead contain the literal spelling from the URL.
			for _, field := range strings.Split(parsed.RawQuery, "&") {
				key, value, _ := strings.Cut(field, "=")
				collect(key, value)
			}
		}
	}
	return values, true
}
