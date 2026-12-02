package smartcore

import (
	"context"
	"encoding/json"
	M "github.com/sagernet/sing/common/metadata"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

type proxyHealthResult struct {
	Schema    int    `json:"schema"`
	Kind      string `json:"kind"`
	OK        bool   `json:"ok"`
	LatencyMS int64  `json:"latencyMs"`
	Status    int    `json:"status"`
	Error     string `json:"error,omitempty"`
	CheckedAt string `json:"checkedAt"`
}

// ProxyHealth checks one fixed HTTPS endpoint through the actual proxy outbound.
// It never falls back to direct, follows redirects, returns bodies or raw errors.
// This is explicit diagnostics, not a background beacon or a general ping.
func (e *Engine) ProxyHealth() string {
	return e.proxyHealthFor("https://www.gstatic.com/generate_204")
}

// ProxyHealthWithOptions accepts only explicit bounded public HTTPS diagnostics.
func (e *Engine) ProxyHealthWithOptions(raw string) string {
	var options struct {
		URL     string `json:"url"`
		Timeout int    `json:"timeout"`
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.DisallowUnknownFields()
	valid := len(raw) <= 4096 && decoder.Decode(&options) == nil && options.Timeout >= 2 && options.Timeout <= 15
	target, err := url.Parse(options.URL)
	valid = valid && err == nil && len(options.URL) <= 2048 && target != nil &&
		target.Scheme == "https" && target.User == nil && target.Hostname() != "" &&
		(target.Port() == "" || target.Port() == "443") && target.RawQuery == "" && target.Fragment == "" && !target.ForceQuery
	if valid {
		host := strings.ToLower(target.Hostname())
		valid = strings.Contains(host, ".") && !strings.HasSuffix(host, ".local") && !strings.HasSuffix(host, ".localhost") && !strings.Contains(host, "%")
		if address, parseErr := netip.ParseAddr(host); parseErr == nil {
			address = address.Unmap()
			valid = address.Zone() == "" && address.IsGlobalUnicast() && !address.IsPrivate() && !address.IsLoopback() && !address.IsLinkLocalUnicast() &&
				!netip.MustParsePrefix("100.64.0.0/10").Contains(address) && !netip.MustParsePrefix("198.18.0.0/15").Contains(address) &&
				!netip.MustParsePrefix("0.0.0.0/8").Contains(address) && !netip.MustParsePrefix("240.0.0.0/4").Contains(address)
		}
	}
	if !valid {
		data, _ := json.Marshal(proxyHealthResult{Schema: 1, Kind: "http-proxy", Error: "proxy-error", CheckedAt: time.Now().UTC().Format(time.RFC3339)})
		return string(data)
	}
	return e.proxyHealthTarget(options.URL, time.Duration(options.Timeout)*time.Second)
}

func (e *Engine) proxyHealthFor(target string) string {
	return e.proxyHealthTarget(target, 5*time.Second)
}
func (e *Engine) proxyHealthTarget(target string, timeout time.Duration) string {
	e.access.Lock()
	defer e.access.Unlock()
	result := proxyHealthResult{Schema: 1, Kind: "http-proxy", CheckedAt: time.Now().UTC().Format(time.RFC3339)}
	encode := func() string { data, _ := json.Marshal(result); return string(data) }
	if e.server == nil || e.server.Instance() == nil || e.server.Instance().Box() == nil {
		result.Error = "unavailable"
		return encode()
	}
	outbound, found := e.server.Instance().Box().Outbound().Outbound("proxy")
	if !found {
		result.Error = "unavailable"
		return encode()
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			return outbound.DialContext(ctx, "tcp", M.ParseSocksaddr(address))
		},
		TLSHandshakeTimeout:    timeout,
		ResponseHeaderTimeout:  timeout,
		MaxResponseHeaderBytes: 16384,
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: timeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		result.Error = "unavailable"
		return encode()
	}
	request.Header.Set("User-Agent", "Vetka/1.0")
	started := time.Now()
	response, err := client.Do(request)
	result.LatencyMS = time.Since(started).Milliseconds()
	if err != nil {
		result.Error = "proxy-error"
		if ctx.Err() != nil {
			result.Error = "timeout"
		}
		return encode()
	}
	defer response.Body.Close()
	result.Status = response.StatusCode
	result.OK = response.StatusCode >= 200 && response.StatusCode < 300
	if !result.OK {
		result.Error = "http-status"
	}
	return encode()
}
