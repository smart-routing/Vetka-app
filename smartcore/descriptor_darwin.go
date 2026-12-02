package smartcore

import "github.com/sagernet/sing-box/experimental/libbox"

// Uses the core's Darwin utun descriptor lookup; no packetFlow KVC/private API.
func TunnelDescriptor() int32 { return libbox.GetTunnelFileDescriptor() }
