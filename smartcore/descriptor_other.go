//go:build !darwin

package smartcore

func TunnelDescriptor() int32 { return -1 }
