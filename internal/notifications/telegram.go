package notifications

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"
)

const telegramHost = "api.telegram.org"
const telegramAddress = telegramHost + ":443"
const requestTimeout = 5 * time.Second
const maxResponseBytes = 16 << 10

// maxHTMLBytes stays well under Telegram's 4096-character message limit.
const maxHTMLBytes = 3072

// telegram talks to the Bot API directly or, when route reports that the
// panel's Xray rule is in place, through Xray's local probe proxy so the
// request leaves through the node pool (Telegram is often blocked for the
// router's own traffic).
type telegram struct {
	client  *http.Client
	proxied *http.Client
	route   func(context.Context) bool
}

// ProxyAddress is Xray's loopback HTTP inbound used for panel traffic.
const ProxyAddress = "127.0.0.1:10808"

func (t *telegram) http(ctx context.Context) *http.Client {
	if t.route != nil && t.proxied != nil && t.route(ctx) {
		return t.proxied
	}
	return t.client
}

type lookupIP func(context.Context, string) ([]net.IPAddr, error)
type dialIP func(context.Context, string, string) (net.Conn, error)

func newTelegram() *telegram {
	return newTelegramWithTimeout(requestTimeout)
}
func newTelegramWithTimeout(timeout time.Duration) *telegram {
	transport := &http.Transport{
		Proxy:               nil, // Deliberately ignores HTTP(S)_PROXY environment variables.
		DialContext:         telegramDial(net.DefaultResolver.LookupIPAddr, (&net.Dialer{Timeout: requestTimeout}).DialContext),
		TLSClientConfig:     &tls.Config{ServerName: telegramHost, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: requestTimeout, ResponseHeaderTimeout: timeout,
		DisableKeepAlives: true, MaxResponseHeaderBytes: maxResponseBytes,
	}
	noRedirect := func(*http.Request, []*http.Request) error { return Error("provider-rejected") }
	proxyURL := &url.URL{Scheme: "http", Host: ProxyAddress}
	proxied := &http.Transport{
		// Only the fixed loopback proxy; the TLS session inside the tunnel
		// still verifies api.telegram.org.
		Proxy: func(request *http.Request) (*url.URL, error) {
			if request.URL.Host != telegramAddress {
				return nil, Error("unsafe-destination")
			}
			return proxyURL, nil
		},
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if network != "tcp" || address != ProxyAddress {
				return nil, Error("unsafe-destination")
			}
			return (&net.Dialer{Timeout: requestTimeout}).DialContext(ctx, network, address)
		},
		TLSClientConfig:     &tls.Config{ServerName: telegramHost, MinVersion: tls.VersionTLS12},
		TLSHandshakeTimeout: requestTimeout, ResponseHeaderTimeout: timeout,
		DisableKeepAlives: true, MaxResponseHeaderBytes: maxResponseBytes,
	}
	return &telegram{
		client:  &http.Client{Transport: transport, Timeout: timeout, CheckRedirect: noRedirect},
		proxied: &http.Client{Transport: proxied, Timeout: timeout, CheckRedirect: noRedirect},
	}
}

func telegramDial(lookup lookupIP, dial dialIP) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != telegramAddress || network != "tcp" {
			return nil, Error("unsafe-destination")
		}
		ips, err := lookup(ctx, telegramHost)
		if err != nil {
			if ctx.Err() != nil {
				return nil, Error("timeout")
			}
			return nil, Error("dns-unavailable")
		}
		if len(ips) == 0 || len(ips) > 32 {
			return nil, Error("dns-unavailable")
		}
		// Reject the entire answer if any entry is unsafe. Connect only to a checked
		// numeric IP, preventing a second DNS lookup/rebinding between check and dial.
		for _, ip := range ips {
			if ip.Zone != "" || !publicDestination(ip.IP) {
				return nil, Error("unsafe-destination")
			}
		}
		for _, ip := range ips {
			conn, err := dial(ctx, "tcp", net.JoinHostPort(ip.IP.String(), "443"))
			if err == nil {
				return conn, nil
			}
			if ctx.Err() != nil {
				return nil, Error("timeout")
			}
		}
		return nil, Error("transport-failed")
	}
}

var specialPrefixes = func() []netip.Prefix {
	// Source-owned exclusions include globally reachable special-purpose
	// allocations too: https://www.iana.org/assignments/iana-ipv4-special-registry
	// and https://www.iana.org/assignments/iana-ipv6-special-registry .
	values := []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.31.196.0/24", "192.52.193.0/24", "192.88.99.0/24", "192.168.0.0/16", "192.175.48.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16", "2620:4f:8000::/48", "3fff::/20"}
	result := make([]netip.Prefix, 0, len(values))
	for _, value := range values {
		result = append(result, netip.MustParsePrefix(value))
	}
	return result
}()

func publicDestination(ip net.IP) bool {
	address, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	address = address.Unmap()
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	if address.Is6() && !netip.MustParsePrefix("2000::/3").Contains(address) {
		return false
	}
	for _, prefix := range specialPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

func (t *telegram) send(parent context.Context, value authority, message string) error {
	return t.sendFormatted(parent, value, message, false)
}

// sendFormatted sends plain text up to 512 bytes, or a closed HTML report up
// to maxHTMLBytes with Telegram's HTML parse mode.
func (t *telegram) sendFormatted(parent context.Context, value authority, message string, formatted bool) error {
	limit := 512
	if formatted {
		limit = maxHTMLBytes
	}
	if !validCredentials(value.BotToken, value.ChatID) || len(message) == 0 || len(message) > limit {
		return Error("provider-rejected")
	}
	payload := telegramMessage{ChatID: value.ChatID, Text: message}
	if formatted {
		payload.ParseMode = "HTML"
	}
	_, err := t.postMessage(parent, value.BotToken, payload)
	return err
}

type telegramMessage struct {
	ChatID    any    `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode,omitempty"`
}

type telegramSendReply struct {
	OK         bool `json:"ok"`
	Parameters struct {
		RetryAfter int64 `json:"retry_after"`
	} `json:"parameters"`
}

func (t *telegram) postMessage(parent context.Context, botToken string, payload telegramMessage) (telegramSendReply, error) {
	var result telegramSendReply
	ctx, cancel := context.WithTimeout(parent, requestTimeout)
	defer cancel()
	data, err := json.Marshal(payload)
	if err != nil {
		return result, Error("provider-rejected")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+telegramAddress+"/bot"+botToken+"/sendMessage", bytes.NewReader(data))
	if err != nil {
		return result, Error("transport-failed")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := t.http(ctx).Do(request)
	if err != nil {
		// Do not return url.Error: its URL contains the secret bot token.
		var safe Error
		if errors.As(err, &safe) {
			return result, safe
		}
		var timeout net.Error
		if ctx.Err() != nil || (errors.As(err, &timeout) && timeout.Timeout()) {
			return result, Error("timeout")
		}
		return result, Error("transport-failed")
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		if ctx.Err() != nil {
			return result, Error("timeout")
		}
		return result, Error("transport-failed")
	}
	if len(body) > maxResponseBytes || json.Unmarshal(body, &result) != nil {
		return telegramSendReply{}, Error("provider-rejected")
	}
	if response.StatusCode != http.StatusTooManyRequests {
		result.Parameters.RetryAfter = 0
	}
	if response.StatusCode != http.StatusOK || !result.OK {
		return result, Error("provider-rejected")
	}
	return result, nil
}
