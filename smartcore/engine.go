// Package smartcore wraps the pinned sing-box libbox so it can be bound by
// gomobile and driven from Swift (iOS).
//
// The package surface is deliberately tiny: Platform, Engine and
// TunnelDescriptor. Every libbox type stays behind unexported types, because
// gomobile would otherwise try to bind the whole core API.
package smartcore

import (
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/experimental/libbox"
)

// Platform is implemented by the OS host and bound by gomobile as
// SmartcorePlatformProtocol.
type Platform interface {
	// OpenTun asks the host to create the tunnel interface described by
	// settingsJSON and to lend its file descriptor. Pinned libbox duplicates
	// this descriptor for sing-tun; the host retains ownership of the original.
	OpenTun(settingsJSON string) (int32, error)
	// Protect is retained in the gomobile host contract; iOS returns true.
	Protect(fd int32) bool
	// Stopped reports that the core stopped on its own rather than on request.
	Stopped()
}

// LocalDNSResolver answers one DNS query for the core's `local` DNS transport.
// Android has no /etc/resolv.conf, so the core's own resolver has no nameserver
// to dial there and every lookup fails; the host answers those queries with the
// system resolver of the current underlay network instead.
//
// The hook is optional. Without it the core keeps its own transport, which is
// what iOS and the host tests rely on.
type LocalDNSResolver interface {
	// RawDNSQuery takes and returns a DNS message in wire format.
	RawDNSQuery(message []byte) ([]byte, error)
}

// Engine owns one sing-box instance. It is bound as SmartcoreEngine.
type Engine struct {
	platform *corePlatform

	access sync.Mutex
	server *libbox.CommandServer
}

// NewEngine creates an engine that routes tunnel and lifecycle callbacks to
// platform. A nil platform is allowed and yields an engine that can run
// configurations without a tun inbound, which is what the tests use.
func NewEngine(platform Platform) *Engine {
	return &Engine{platform: newCorePlatform(platform)}
}

// Start runs config. It blocks until the core has started or failed, and
// refuses to start twice; call Stop first.
//
// The returned error never echoes config, because config carries credentials.
func (e *Engine) Start(config string) error {
	e.access.Lock()
	defer e.access.Unlock()
	if e.server != nil {
		return errors.New("smartcore: already started")
	}
	prepared, err := preparePlatformConfig(config, e.platform.UnderNetworkExtension())
	if err != nil {
		return err
	}
	if err := setupCore(); err != nil {
		return err
	}
	server, err := libbox.NewCommandServer(e.platform, e.platform)
	if err != nil {
		return errors.New("smartcore: cannot initialize core")
	}
	if err := server.StartOrReloadService(prepared, &libbox.OverrideOptions{}); err != nil {
		_ = server.CloseService()
		server.Close()
		return configError(err, config)
	}
	e.server = server
	return nil
}

// Stop shuts the core down. Calling it on a stopped engine is not an error.
func (e *Engine) Stop() error {
	e.access.Lock()
	defer e.access.Unlock()
	server := e.server
	e.server = nil
	if server == nil {
		return nil
	}
	err := server.CloseService()
	server.Close()
	if err != nil {
		return errors.New("smartcore: cannot stop core")
	}
	return nil
}

// Reload uses the existing libbox service lifecycle while the host keeps its
// NEPacketTunnelProvider and original utun descriptor alive. libbox owns only a
// duplicate descriptor. Invalid configurations are rejected before closing the
// current service; the host restores its previous config if starting fails.
func (e *Engine) Reload(config string) error {
	e.access.Lock()
	defer e.access.Unlock()
	if e.server == nil {
		return errors.New("smartcore: not started")
	}
	prepared, err := preparePlatformConfig(config, e.platform.UnderNetworkExtension())
	if err != nil {
		return err
	}
	if err := libbox.CheckConfig(prepared); err != nil {
		return configError(err, config)
	}
	if err := e.server.StartOrReloadService(prepared, &libbox.OverrideOptions{}); err != nil {
		return configError(err, config)
	}
	return nil
}

// The Swift provider keeps includeAllNetworks enabled in both global and
// selective routing modes. sing-tun's mixed/system stacks use local kernel
// sockets and cannot operate under that policy. Keep this adaptation at the
// iOS core boundary so persisted configurations and live reloads agree with
// the actual NetworkExtension policy, without changing desktop configs.
func preparePlatformConfig(config string, networkExtension bool) (string, error) {
	if !networkExtension {
		return config, nil
	}
	var document map[string]any
	if json.Unmarshal([]byte(config), &document) != nil || document == nil {
		return "", errors.New("smartcore: invalid configuration")
	}
	if inbounds, ok := document["inbounds"].([]any); ok {
		for _, value := range inbounds {
			if inbound, ok := value.(map[string]any); ok && inbound["type"] == "tun" {
				inbound["stack"] = "gvisor"
			}
		}
	}
	prepared, err := json.Marshal(document)
	if err != nil {
		return "", errors.New("smartcore: invalid configuration")
	}
	return string(prepared), nil
}

// UpdateNetwork forwards the host's notion of the current uplink to the core.
// The host is expected to call it before Start and again on every path change;
// updates are cached and replayed when the core registers its monitor.
//
// index below zero means "no usable network" and is not forwarded.
func (e *Engine) UpdateNetwork(name string, index int32, kind int32, expensive bool, constrained bool) {
	e.platform.updateNetwork(name, index, kind, expensive, constrained)
}

// SetLocalDNS routes the core's `local` DNS transport through resolver. The
// host must call it before Start: libbox reads the hook once, while it builds
// the DNS transports of a configuration, and never asks again.
func (e *Engine) SetLocalDNS(resolver LocalDNSResolver) {
	e.platform.setLocalDNS(resolver)
}

var (
	setupOnce sync.Once
	setupErr  error
)

// workDir is the parent directory for the core's scratch files. Android has no
// /tmp, so os.MkdirTemp with an empty dir fails there and the core never
// starts; the host passes its own cache directory instead. iOS leaves it empty
// and relies on TMPDIR.
var workDir string

// SetWorkDir tells the core where to keep its private scratch files. The host
// must call it before the first Engine.Start on platforms without a system
// temporary directory (Android).
func SetWorkDir(dir string) {
	workDir = dir
}

// setupCore points the core's file manager, crash log and configuration
// snapshot at a private temporary directory. Without it those paths default to
// the process working directory, which would scatter files next to the binary.
func setupCore() error {
	setupOnce.Do(func() {
		dir, err := os.MkdirTemp(workDir, "smartcore")
		if err != nil {
			setupErr = errors.New("smartcore: cannot create working directory")
			return
		}
		// sing's filemanager.BasePath only recognises a leading "/" as absolute,
		// and cachefile absolutizes cache.db once before OpenFile absolutizes it
		// again. That is a no-op on Unix but yields C:\dir\C:\dir\cache.db on
		// Windows, so the in-process core is used on iOS and Android.
		// Windows drives the official sing-box binary as a child process.
		setupErr = libbox.Setup(&libbox.SetupOptions{
			BasePath:          dir,
			WorkingPath:       dir,
			TempPath:          dir,
			FixAndroidStack:   runtime.GOOS == "android",
			LogMaxLines:       300,
			CrashReportSource: "smartcore",
		})
		if setupErr != nil {
			setupErr = errors.New("smartcore: cannot initialize working directory")
		}
	})
	return setupErr
}

// configError keeps the structure of a core failure while stripping every
// string value that appeared in the configuration. When the configuration
// cannot be parsed its values cannot be enumerated, so the cause is dropped
// entirely rather than risk echoing a credential.
func configError(cause error, config string) error {
	message := cause.Error()
	secrets, parsed := collectStrings(config)
	if !parsed || strings.Contains(message, config) {
		return errors.New("smartcore: invalid configuration")
	}
	for _, secret := range secrets {
		message = strings.ReplaceAll(message, secret, "[redacted]")
	}
	return errors.New("smartcore: " + message)
}

func collectStrings(config string) ([]string, bool) {
	var decoded any
	if json.Unmarshal([]byte(config), &decoded) != nil {
		return nil, false
	}
	var found []string
	var walk func(value any)
	walk = func(value any) {
		switch typed := value.(type) {
		case string:
			// Below four characters a value is more likely to be a schema
			// keyword than a secret, and redacting it garbles the message.
			if len(typed) >= 4 {
				found = append(found, typed)
			}
		case []any:
			for _, item := range typed {
				walk(item)
			}
		case map[string]any:
			for _, item := range typed {
				walk(item)
			}
		}
	}
	walk(decoded)
	// Longest first, so a short value cannot shred a longer one mid-replace.
	sort.Slice(found, func(i, j int) bool { return len(found[i]) > len(found[j]) })
	return found, true
}

// tunSettings is the wire format consumed by the host's OpenTun.
type tunSettings struct {
	MTU      int      `json:"mtu"`
	IPv4     []string `json:"ipv4"`
	Masks    []string `json:"masks"`
	IPv6     []string `json:"ipv6"`
	Prefixes []int    `json:"prefixes"`
	DNS      []string `json:"dns"`
}

type networkState struct {
	valid       bool
	name        string
	index       int32
	kind        int32
	expensive   bool
	constrained bool
}

// corePlatform adapts the host Platform to the two libbox interfaces the
// command server requires.
type corePlatform struct {
	user     Platform
	localDNS LocalDNSResolver

	access      sync.Mutex
	network     networkState
	myInterface string
	monitor     libbox.InterfaceUpdateListener
}

var (
	_ libbox.PlatformInterface    = (*corePlatform)(nil)
	_ libbox.CommandServerHandler = (*corePlatform)(nil)
)

func newCorePlatform(user Platform) *corePlatform {
	return &corePlatform{user: user}
}

func (p *corePlatform) updateNetwork(name string, index int32, kind int32, expensive bool, constrained bool) {
	state := networkState{
		valid:       index >= 0 && name != "",
		name:        name,
		index:       index,
		kind:        kind,
		expensive:   expensive,
		constrained: constrained,
	}
	p.access.Lock()
	p.network = state
	monitor := p.monitor
	p.access.Unlock()
	if monitor != nil && state.valid {
		monitor.UpdateDefaultInterface(state.name, state.index, state.expensive, state.constrained)
		monitor.UpdateNetworkPath("")
	}
}

func (p *corePlatform) OpenTun(options libbox.TunOptions) (int32, error) {
	if p.user == nil {
		return -1, errors.New("smartcore: no platform tunnel")
	}
	settings, err := encodeTunSettings(options)
	if err != nil {
		return -1, err
	}
	descriptor, err := p.user.OpenTun(settings)
	if err != nil {
		return -1, errors.New("smartcore: platform refused tunnel")
	}
	if descriptor < 0 {
		return -1, errors.New("smartcore: platform returned no descriptor")
	}
	return descriptor, nil
}

func encodeTunSettings(options libbox.TunOptions) (string, error) {
	settings := tunSettings{MTU: int(options.GetMTU())}
	for addresses := options.GetInet4Address(); addresses.HasNext(); {
		prefix := addresses.Next()
		settings.IPv4 = append(settings.IPv4, prefix.Address())
		settings.Masks = append(settings.Masks, prefix.Mask())
	}
	for addresses := options.GetInet6Address(); addresses.HasNext(); {
		prefix := addresses.Next()
		settings.IPv6 = append(settings.IPv6, prefix.Address())
		settings.Prefixes = append(settings.Prefixes, int(prefix.Prefix()))
	}
	servers, err := options.GetDNSServerAddress()
	if err != nil {
		return "", errors.New("smartcore: cannot resolve tunnel dns")
	}
	for servers.HasNext() {
		settings.DNS = append(settings.DNS, servers.Next())
	}
	encoded, err := json.Marshal(settings)
	if err != nil {
		return "", errors.New("smartcore: cannot encode tunnel settings")
	}
	return string(encoded), nil
}

func (p *corePlatform) StartDefaultInterfaceMonitor(listener libbox.InterfaceUpdateListener) error {
	p.access.Lock()
	p.monitor = listener
	state := p.network
	p.access.Unlock()
	// The host reports the path before the core exists, so replay it.
	if state.valid {
		listener.UpdateDefaultInterface(state.name, state.index, state.expensive, state.constrained)
	}
	return nil
}

func (p *corePlatform) CloseDefaultInterfaceMonitor(libbox.InterfaceUpdateListener) error {
	p.access.Lock()
	p.monitor = nil
	p.access.Unlock()
	return nil
}

func (p *corePlatform) GetInterfaces() (libbox.NetworkInterfaceIterator, error) {
	p.access.Lock()
	state := p.network
	mine := p.myInterface
	p.access.Unlock()
	if !state.valid || state.name == mine {
		return &interfaceIterator{}, nil
	}
	return &interfaceIterator{items: []*libbox.NetworkInterface{{
		Index: state.index,
		// The host owns the real MTU; this only feeds outbound binding.
		MTU:  1500,
		Name: state.name,
		// libbox expects kernel IFF_* flags and skips interfaces without IFF_UP.
		Flags:   0x1 | 0x2 | 0x40, // UP | BROADCAST | RUNNING
		Type:    state.kind,
		Metered: state.expensive,
	}}}, nil
}

func (p *corePlatform) RegisterMyInterface(name string) {
	p.access.Lock()
	p.myInterface = name
	p.access.Unlock()
}

func (p *corePlatform) setLocalDNS(resolver LocalDNSResolver) {
	p.access.Lock()
	p.localDNS = resolver
	p.access.Unlock()
}

// LocalDNSTransport hands the core's `local` DNS transport to the host when the
// host offered a resolver, and stays nil otherwise so that the core keeps its
// own transport.
func (p *corePlatform) LocalDNSTransport() libbox.LocalDNSTransport {
	p.access.Lock()
	resolver := p.localDNS
	p.access.Unlock()
	if resolver == nil {
		return nil
	}
	return &localDNSTransport{resolver: resolver}
}

// localDNSTransport adapts a host LocalDNSResolver to libbox. libbox calls
// Exchange from a goroutine of its own and races it against the query context,
// so blocking here is expected.
type localDNSTransport struct {
	resolver LocalDNSResolver
}

var _ libbox.LocalDNSTransport = (*localDNSTransport)(nil)

// Raw reports that the host exchanges whole DNS messages, which keeps question
// types beyond A and AAAA working.
func (t *localDNSTransport) Raw() bool { return true }

func (t *localDNSTransport) Lookup(*libbox.ExchangeContext, string, string) error {
	return errors.New("smartcore: host dns resolver exchanges raw messages")
}

func (t *localDNSTransport) Exchange(ctx *libbox.ExchangeContext, message []byte) error {
	response, err := t.resolver.RawDNSQuery(message)
	if err != nil {
		// The cause stays behind: it may quote the queried name, and the core
		// already reports that itself.
		return errors.New("smartcore: host dns query failed")
	}
	ctx.RawSuccess(response)
	return nil
}

// iOS binds outbound traffic through the default interface monitor.
func (p *corePlatform) UsePlatformAutoDetectInterfaceControl() bool {
	return runtime.GOOS == "android" && p.user != nil
}

func (p *corePlatform) AutoDetectInterfaceControl(fd int32) error {
	if p.user == nil || p.user.Protect(fd) {
		return nil
	}
	return errors.New("smartcore: host refused to protect socket")
}

func (p *corePlatform) UseProcFS() bool { return runtime.GOOS == "android" }

func (p *corePlatform) FindConnectionOwner(int32, string, int32, string, int32) (*libbox.ConnectionOwner, error) {
	return nil, os.ErrInvalid
}

func (p *corePlatform) UnderNetworkExtension() bool { return C.IsIos && p.user != nil }

func (p *corePlatform) IncludeAllNetworks() bool { return p.UnderNetworkExtension() }

func (p *corePlatform) ReadWIFIState() *libbox.WIFIState { return nil }

func (p *corePlatform) ClearDNSCache() {}

func (p *corePlatform) SendNotification(*libbox.Notification) error { return nil }

func (p *corePlatform) CancelNotification(string, int32) error { return nil }

func (p *corePlatform) StartNeighborMonitor(libbox.NeighborUpdateListener) error { return nil }

func (p *corePlatform) CloseNeighborMonitor(libbox.NeighborUpdateListener) error { return nil }

func (p *corePlatform) UsePlatformShell() bool { return false }

func (p *corePlatform) CheckPlatformShell() error { return os.ErrInvalid }

func (p *corePlatform) OpenShellSession(*libbox.PlatformUser, string, libbox.StringIterator, string, int32, int32) (libbox.ShellSession, error) {
	return nil, os.ErrInvalid
}

func (p *corePlatform) LookupUser(string) (*libbox.PlatformUser, error) { return nil, os.ErrInvalid }

func (p *corePlatform) LookupSFTPServer() (string, error) { return "", os.ErrInvalid }

func (p *corePlatform) ReadSystemSSHHostKey() (string, error) { return "", os.ErrInvalid }

func (p *corePlatform) TailscaleHostname() string { return "" }

func (p *corePlatform) UsePlatformBridge() bool { return false }

func (p *corePlatform) CreateBridge(*libbox.BridgeOptions) (libbox.BridgeSession, error) {
	return nil, os.ErrInvalid
}

// ServiceStop is called by the core when it terminates itself. The engine's
// bookkeeping is left alone on purpose: touching it here would race with a
// concurrent Stop that already holds the engine lock.
func (p *corePlatform) ServiceStop() error {
	if p.user != nil {
		go p.user.Stopped()
	}
	return nil
}

func (p *corePlatform) ServiceReload() error { return nil }

func (p *corePlatform) GetSystemProxyStatus() (*libbox.SystemProxyStatus, error) {
	return &libbox.SystemProxyStatus{}, nil
}

func (p *corePlatform) SetSystemProxyEnabled(bool) error { return os.ErrInvalid }

func (p *corePlatform) TriggerNativeCrash() error { return os.ErrInvalid }

func (p *corePlatform) WriteDebugMessage(string) {}

func (p *corePlatform) ConnectSSHAgent() (int32, error) { return -1, os.ErrInvalid }

type interfaceIterator struct {
	items []*libbox.NetworkInterface
}

func (i *interfaceIterator) Next() *libbox.NetworkInterface {
	if len(i.items) == 0 {
		return nil
	}
	value := i.items[0]
	i.items = i.items[1:]
	return value
}

func (i *interfaceIterator) HasNext() bool { return len(i.items) > 0 }
