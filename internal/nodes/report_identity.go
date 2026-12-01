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
	privateValues, validPrivateValues := reportPrivateValues(r)
	for _, node := range r.Nodes {
		if !requested[node.OutboundTag] {
			continue
		}
		profile := node.VLESS
		name := reportDisplayName(node.Name, displayAddress(profile.Host, profile.Port))
		if !validPrivateValues || containsReportPrivateValue(name, privateValues) {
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

func containsReportPrivateValue(name string, privateValues map[string]struct{}) bool {
	if name == "" {
		return false
	}
	name = strings.ToLower(name)
	for value := range privateValues {
		if strings.Contains(name, value) {
			return true
		}
	}
	return false
}

func reportPrivateValues(registry Registry) (map[string]struct{}, bool) {
	values := make(map[string]struct{})
	collect := func(parts ...string) {
		for _, part := range parts {
			if part = strings.TrimSpace(part); part != "" {
				values[strings.ToLower(part)] = struct{}{}
			}
		}
	}
	for _, node := range registry.Nodes {
		profile := node.VLESS
		collect(node.ID, node.OutboundTag, node.SourceKey, node.Source.SubscriptionID, profile.Host, profile.ServerName,
			profile.HostHeader, profile.Authority, profile.UUID, profile.PublicKey, profile.ShortID, profile.ServiceName)
		collect(reportRouteSegments(profile.ServiceName)...)
		for _, source := range []string{profile.Path, profile.SpiderX} {
			if !collectReportRoute(source, false, collect) {
				return nil, false
			}
		}
	}
	for _, subscription := range registry.Subscriptions {
		collect(subscription.ID)
		for _, source := range []string{subscription.URL, subscription.FallbackURL} {
			if !collectReportRoute(source, true, collect) {
				return nil, false
			}
		}
	}
	return values, true
}

func collectReportRoute(source string, requireHost bool, collect func(...string)) bool {
	if source == "" {
		return true
	}
	parsed, err := url.Parse(source)
	if err != nil || requireHost && parsed.Hostname() == "" {
		return false
	}
	query, err := url.ParseQuery(parsed.RawQuery)
	if err != nil {
		return false
	}
	collect(parsed.Hostname())
	collect(reportRouteSegments(parsed.Path)...)
	collect(reportRouteSegments(parsed.Fragment)...)
	for key, values := range query {
		collect(key)
		collect(values...)
	}
	// Retain the literal spelling too. Query decoding changes '+' to a space.
	for _, field := range strings.Split(parsed.RawQuery, "&") {
		key, value, _ := strings.Cut(field, "=")
		collect(key, value)
	}
	return true
}

func reportRouteSegments(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune("/;?&=#", r) })
}
