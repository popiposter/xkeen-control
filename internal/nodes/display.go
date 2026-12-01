package nodes

import (
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

type countryHint struct {
	code    string
	name    string
	flag    string
	aliases []string
}

var (
	genericNodeName = regexp.MustCompile(`(?i)^(node|imported node)(\s+\d+)?$`)
	// unsafeReportName matches stored names that could carry an endpoint, a
	// credential or an outbound tag: an IPv4 or IPv6 address, a host name, a
	// URL or user@host form, a UUID, a hex run of eight or more (REALITY
	// short IDs and keys), a long token or a managed outbound tag. Shorter
	// hex runs are indistinguishable from ordinary words.
	unsafeReportName = regexp.MustCompile(`(?i)\d{1,3}(?:\.\d{1,3}){3}|[0-9a-f]{0,4}:[0-9a-f]{0,4}:[0-9a-f:]*|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.[a-z]{2,}|://|@|[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}|[0-9a-f]{8,}|[a-z0-9_+/=-]{24,}|proxy-node-`)
	// Lowercase ISO hints in names require a deliberate numbered provider form.
	// A bare natural-language "by" is never a Belarus hint.
	numberedCountryCode = regexp.MustCompile(`(?:^|[^\pL\pN])(?i:(ru|by))[-_][0-9]+(?:$|[^\pL\pN])`)
	countryHints        = []countryHint{
		{code: "AM", name: "Armenia", flag: "🇦🇲", aliases: []string{"armenia", "arm"}},
		{code: "AT", name: "Austria", flag: "🇦🇹", aliases: []string{"austria", "aut"}},
		{code: "BG", name: "Bulgaria", flag: "🇧🇬", aliases: []string{"bulgaria", "bgr"}},
		{code: "BY", name: "Belarus", flag: "🇧🇾", aliases: []string{"belarus", "belarusian", "blr", "беларусь", "белоруссия"}},
		{code: "CA", name: "Canada", flag: "🇨🇦", aliases: []string{"canada", "can"}},
		{code: "CZ", name: "Czechia", flag: "🇨🇿", aliases: []string{"czechia", "czech", "cze"}},
		{code: "DE", name: "Germany", flag: "🇩🇪", aliases: []string{"germany", "deu", "ger"}},
		{code: "EE", name: "Estonia", flag: "🇪🇪", aliases: []string{"estonia", "est"}},
		{code: "ES", name: "Spain", flag: "🇪🇸", aliases: []string{"spain", "esp"}},
		{code: "FI", name: "Finland", flag: "🇫🇮", aliases: []string{"finland", "fin"}},
		{code: "FR", name: "France", flag: "🇫🇷", aliases: []string{"france", "fra"}},
		{code: "GB", name: "Britain", flag: "🇬🇧", aliases: []string{"britain", "united kingdom", "gbr", "uk"}},
		{code: "IL", name: "Israel", flag: "🇮🇱", aliases: []string{"israel", "isr"}},
		{code: "IN", name: "India", flag: "🇮🇳", aliases: []string{"india", "ind"}},
		{code: "KZ", name: "Kazakhstan", flag: "🇰🇿", aliases: []string{"kazakhstan", "kaz"}},
		{code: "LV", name: "Latvia", flag: "🇱🇻", aliases: []string{"latvia", "lva"}},
		{code: "NL", name: "Netherlands", flag: "🇳🇱", aliases: []string{"netherlands", "nld", "nl", "amsterdam", "ams"}},
		{code: "PL", name: "Poland", flag: "🇵🇱", aliases: []string{"poland", "pol", "pl"}},
		{code: "RO", name: "Romania", flag: "🇷🇴", aliases: []string{"romania", "romanian", "rou", "румыния"}},
		{code: "RU", name: "Russia", flag: "🇷🇺", aliases: []string{"russia", "russian", "rus", "россия", "рф"}},
		{code: "SE", name: "Sweden", flag: "🇸🇪", aliases: []string{"sweden", "swe"}},
		{code: "SG", name: "Singapore", flag: "🇸🇬", aliases: []string{"singapore", "sgp"}},
		{code: "TH", name: "Thailand", flag: "🇹🇭", aliases: []string{"thailand", "tha"}},
		{code: "TR", name: "Turkey", flag: "🇹🇷", aliases: []string{"turkey", "tur"}},
		{code: "AE", name: "UAE", flag: "🇦🇪", aliases: []string{"uae", "united arab emirates", "are"}},
		{code: "US", name: "USA", flag: "🇺🇸", aliases: []string{"usa", "united states", "us"}},
		{code: "UZ", name: "Uzbekistan", flag: "🇺🇿", aliases: []string{"uzbekistan", "uzb"}},
	}
)

func nodeDisplayName(name, host string) (string, string) {
	name = safeName(name, "Imported node")
	hint, ok := inferCountry(name, host)
	if genericNodeName.MatchString(name) {
		label := shortHostLabel(host)
		if ok {
			return strings.TrimSpace(hint.flag + " " + hint.name + " · " + label), hint.code
		}
		return label, ""
	}
	if ok && !containsFlag(name) {
		return hint.flag + " " + name, hint.code
	}
	if ok {
		return name, hint.code
	}
	return name, ""
}

func displayAddress(host string, port int) string {
	return net.JoinHostPort(host, strconv.Itoa(port))
}

func inferCountry(name, host string) (countryHint, bool) {
	// A provider's explicit country flag is stronger than a hostname hint.
	for _, hint := range countryHints {
		if strings.Contains(name, hint.flag) {
			return hint, true
		}
	}
	nameWords := hintWords(name)
	hostWords := hintWords(host)
	nameCodes := exactHintWords(name)
	for _, match := range numberedCountryCode.FindAllStringSubmatch(name, -1) {
		nameCodes[strings.ToUpper(match[1])] = true
	}
	for _, hint := range countryHints {
		// Short policy codes in prose must retain explicit uppercase spelling or
		// the numbered form above. Host tokens remain case-insensitive hints.
		if (hint.code == "RU" || hint.code == "BY") && (nameCodes[hint.code] || hostWords[strings.ToLower(hint.code)]) {
			return hint, true
		}
		for _, alias := range hint.aliases {
			if nameWords[alias] || hostWords[alias] {
				return hint, true
			}
		}
	}
	return countryHint{}, false
}

func subscriptionCountryDisabledByDefault(name, host string) bool {
	hint, ok := inferCountry(name, host)
	return ok && (hint.code == "RU" || hint.code == "BY" || hint.code == "TR")
}

func nodeNameWL(name string) bool {
	return hintWords(name)["wl"]
}

func subscriptionNodeDisabledByDefault(name, host string) bool {
	return nodeNameWL(name) || subscriptionCountryDisabledByDefault(name, host)
}

func hintWords(value string) map[string]bool {
	return exactHintWords(strings.ToLower(value))
}

func exactHintWords(value string) map[string]bool {
	result := make(map[string]bool)
	for _, item := range strings.FieldsFunc(value, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r))
	}) {
		result[item] = true
	}
	return result
}

func containsFlag(value string) bool {
	count := 0
	for _, r := range value {
		if r >= 0x1F1E6 && r <= 0x1F1FF {
			count++
			if count >= 2 {
				return true
			}
		} else {
			count = 0
		}
	}
	return false
}

func shortHostLabel(host string) string {
	host = strings.TrimSpace(host)
	if parsed := net.ParseIP(host); parsed != nil {
		return parsed.String()
	}
	if first, _, ok := strings.Cut(host, "."); ok && first != "" {
		return first
	}
	return host
}

// ReportLabel names a node for an external report such as the Telegram
// nightly summary. It uses only the stored name and the inferred country,
// never the endpoint: a generic name (whose display name would carry the
// host), or a stored name that could carry an endpoint or a credential (for
// example a provider fragment), becomes "<flag> <country> · Node <position>".
func ReportLabel(node PublicNode, position int) string {
	var hint countryHint
	found := false
	for _, candidate := range countryHints {
		if candidate.code == node.CountryCode {
			hint, found = candidate, true
			break
		}
	}
	name := ReportDisplayName(node)
	if name == "" {
		label := fmt.Sprintf("Node %d", position)
		if found {
			return hint.flag + " " + hint.name + " · " + label
		}
		return label
	}
	if found && !containsFlag(name) {
		return hint.flag + " " + name
	}
	return name
}

// ReportDisplayName returns the stored name only when suitable for an external
// report. An empty result lets the caller supply a context-specific fallback.
func ReportDisplayName(node PublicNode) string {
	name := safeName(node.Name, "")
	if genericNodeName.MatchString(name) || unsafeReportName.MatchString(name) || node.Address != "" && strings.Contains(strings.ToLower(name), strings.ToLower(node.Address)) {
		return ""
	}
	return name
}
