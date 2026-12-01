package nodes

import (
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ReportIdentity contains only the optional presentation fields used outside
// the router. The map key used by ReportIdentities stays local.
type ReportIdentity struct {
	Name        string
	CountryCode string
}

var reportOrdinal = regexp.MustCompile(`#[0-9]+`)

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

func containsReportPrivateValue(name string, privateValues map[string]bool) bool {
	if name == "" {
		return false
	}
	name = strings.ToLower(name)
	for value, wholeToken := range privateValues {
		if !wholeToken && strings.Contains(name, value) {
			return true
		}
	}
	// An ordinal such as #1 is one display token. A route component such as
	// /s or format=1 need not suppress unrelated words or numbered names.
	for word := range exactHintWords(reportOrdinal.ReplaceAllString(name, " ")) {
		if privateValues[word] {
			return true
		}
	}
	return false
}

func reportPrivateValues(registry Registry) (map[string]bool, bool) {
	values := make(map[string]bool)
	add := func(route bool, parts ...string) {
		for _, part := range parts {
			part = strings.ToLower(strings.TrimSpace(part))
			if part == "" {
				continue
			}
			wholeToken := route && utf8.RuneCountInString(part) == 1
			if existing, seen := values[part]; !seen || existing {
				values[part] = wholeToken
			}
		}
	}
	collectIdentity := func(parts ...string) { add(false, parts...) }
	collectRoute := func(parts ...string) { add(true, parts...) }
	for _, node := range registry.Nodes {
		profile := node.VLESS
		collectIdentity(node.ID, node.OutboundTag, node.SourceKey, node.Source.SubscriptionID, profile.Host, profile.ServerName,
			profile.HostHeader, profile.Authority, profile.UUID, profile.PublicKey, profile.ShortID, profile.ServiceName)
		collectRoute(reportRouteSegments(profile.ServiceName)...)
		for _, source := range []string{profile.Path, profile.SpiderX} {
			if !collectReportRoute(source, false, collectIdentity, collectRoute) {
				return nil, false
			}
		}
	}
	for _, subscription := range registry.Subscriptions {
		collectIdentity(subscription.ID)
		for _, source := range []string{subscription.URL, subscription.FallbackURL} {
			if !collectReportRoute(source, true, collectIdentity, collectRoute) {
				return nil, false
			}
		}
	}
	return values, true
}

func collectReportRoute(source string, requireHost bool, collectIdentity, collectRoute func(...string)) bool {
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
	collectIdentity(parsed.Hostname())
	collectRoute(reportRouteSegments(parsed.Path)...)
	collectRoute(reportRouteSegments(parsed.Fragment)...)
	for key, values := range query {
		collectRoute(key)
		collectRoute(values...)
	}
	// Retain the literal spelling too. Query decoding changes '+' to a space.
	for _, field := range strings.Split(parsed.RawQuery, "&") {
		key, value, _ := strings.Cut(field, "=")
		collectRoute(key, value)
	}
	return true
}

func reportRouteSegments(value string) []string {
	return strings.FieldsFunc(value, func(r rune) bool { return strings.ContainsRune("/;?&=#", r) })
}
