package smartcore

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	SJSON "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
)

const profileProbeURL = "https://www.gstatic.com/generate_204"

var profileProbeSlots = make(chan struct{}, 3)

// ProfileProbe owns an isolated, inbound-free core context. It never uses the
// active Engine or CommandServer, never opens a TUN/listener and never reloads
// routes. The iOS host must run it in the extension while its VPN is active.
type ProfileProbe struct {
	ctx    context.Context
	cancel context.CancelFunc
	once   sync.Once
}

func NewProfileProbe() *ProfileProbe {
	ctx, cancel := context.WithCancel(context.Background())
	return &ProfileProbe{ctx: ctx, cancel: cancel}
}

func (p *ProfileProbe) Cancel() { p.cancel() }

type profileProbeResult struct {
	Schema    int    `json:"schema"`
	Kind      string `json:"kind"`
	OK        bool   `json:"ok"`
	LatencyMS *int64 `json:"latencyMs"`
	ElapsedMS int64  `json:"elapsedMs"`
	Status    int    `json:"status"`
	Error     string `json:"error,omitempty"`
}

// Run accepts only the private compiler's bounded, no-inbound configuration.
// All failures are allowlisted; configs, underlying errors and bodies stay out
// of replies. The deadline covers queueing, initialization and HTTP response.
func (p *ProfileProbe) Run(config string) string {
	result := profileProbeResult{Schema: 1, Kind: "https-outbound", Error: "unavailable"}
	p.once.Do(func() { result = runProfileProbe(p.ctx, config, profileProbeURL, nil) })
	data, _ := json.Marshal(result)
	return string(data)
}

func runProfileProbe(parent context.Context, config, target string, transportWrapper func(*http.Transport) http.RoundTripper) profileProbeResult {
	result := profileProbeResult{Schema: 1, Kind: "https-outbound"}
	started := time.Now()
	ctx, cancel := context.WithTimeout(parent, 4*time.Second)
	defer cancel()
	finish := func(reason string) profileProbeResult {
		result.ElapsedMS = time.Since(started).Milliseconds()
		result.Error = reason
		if errors.Is(ctx.Err(), context.Canceled) {
			result.Error = "cancelled"
		}
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			result.Error = "timeout"
		}
		if result.Error != "" {
			result.OK = false
			result.LatencyMS = nil
		}
		return result
	}
	select {
	case profileProbeSlots <- struct{}{}:
		defer func() { <-profileProbeSlots }()
	case <-ctx.Done():
		return finish("cancelled")
	}
	if len(config) == 0 || len(config) > 65536 {
		return finish("configuration")
	}
	var document map[string]json.RawMessage
	if json.Unmarshal([]byte(config), &document) != nil {
		return finish("configuration")
	}
	// Reject listeners, services, external APIs and direct/group masquerading as
	// the profile. Bootstrap DNS may be direct; the control request never is.
	for _, field := range []string{"inbounds", "services", "experimental", "certificate_providers"} {
		if raw, found := document[field]; found && string(raw) != "[]" {
			return finish("configuration")
		}
	}
	var outbounds []struct {
		Type   string `json:"type"`
		Tag    string `json:"tag"`
		Detour string `json:"detour"`
	}
	var endpoints []struct {
		Type string `json:"type"`
		Tag  string `json:"tag"`
	}
	if json.Unmarshal(document["outbounds"], &outbounds) != nil {
		return finish("configuration")
	}
	if raw, found := document["endpoints"]; found && json.Unmarshal(raw, &endpoints) != nil {
		return finish("configuration")
	}
	proxyCount := 0
	allowed := map[string]bool{"http": true, "socks": true, "vless": true, "vmess": true, "trojan": true, "shadowsocks": true, "hysteria2": true, "tuic": true}
	for _, outbound := range outbounds {
		if outbound.Tag == "proxy" && allowed[outbound.Type] && outbound.Detour == "" {
			proxyCount++
		} else if outbound.Tag != "direct" || outbound.Type != "direct" || outbound.Detour != "" {
			return finish("configuration")
		}
	}
	for _, endpoint := range endpoints {
		if endpoint.Tag == "proxy" && endpoint.Type == "wireguard" {
			proxyCount++
		} else {
			return finish("configuration")
		}
	}
	if proxyCount != 1 {
		return finish("configuration")
	}
	ctx = box.Context(ctx, include.InboundRegistry(), include.OutboundRegistry(), include.EndpointRegistry(),
		include.DNSTransportRegistry(), include.ServiceRegistry(), include.CertificateProviderRegistry())
	options, err := SJSON.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	if err != nil {
		return finish("configuration")
	}
	options.Log = &option.LogOptions{Disabled: true}
	instance, err := box.New(box.Options{Context: ctx, Options: options})
	if err != nil {
		return finish("configuration")
	}
	defer func() { cancel(); instance.Close() }()
	if err = instance.Start(); err != nil {
		return finish("proxy-error")
	}
	if ctx.Err() != nil {
		return finish("cancelled")
	}
	outbound, found := instance.Outbound().Outbound("proxy")
	if !found {
		return finish("configuration")
	}
	transport := &http.Transport{
		// Every probe has a fresh instance/transport. Let the server finish its
		// response before CloseIdleConnections below; Connection: close can
		// otherwise race a QUIC proxy's full-duplex stream teardown.
		DisableKeepAlives: false,
		// net/http cancels its transient dial context once a connection has
		// been adopted. QUIC-backed outbounds bind a session to that context;
		// use the probe's total deadline/cancellation instead so adoption does
		// not destroy a valid Hysteria2/TUIC session before the HTTPS response.
		DialContext: func(_ context.Context, _, address string) (net.Conn, error) {
			return outbound.DialContext(ctx, "tcp", M.ParseSocksaddr(address))
		},
		TLSHandshakeTimeout:    4 * time.Second,
		ResponseHeaderTimeout:  4 * time.Second,
		MaxResponseHeaderBytes: 16384,
	}
	defer transport.CloseIdleConnections()
	var roundTripper http.RoundTripper = transport
	if transportWrapper != nil {
		roundTripper = transportWrapper(transport)
	}
	client := &http.Client{Transport: roundTripper, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return finish("configuration")
	}
	request.Header.Set("Cache-Control", "no-cache, no-store")
	request.Header.Set("User-Agent", "Vetka/1.0")
	httpStarted := time.Now()
	response, err := client.Do(request)
	if err != nil {
		return finish("proxy-error")
	}
	defer response.Body.Close()
	result.Status = response.StatusCode
	if result.Status != http.StatusNoContent {
		return finish("http-status")
	}
	// Round up a real sub-ms duration, never manufacture a 0/5-ms success.
	latency := (time.Since(httpStarted).Nanoseconds() + int64(time.Millisecond) - 1) / int64(time.Millisecond)
	result.OK = true
	result.LatencyMS = &latency
	return finish("")
}
