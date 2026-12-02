package smartcore

import (
	"encoding/json"
	"testing"
)

func TestNetworkExtensionUsesUserspaceStackWithoutChangingRouting(t *testing.T) {
	for _, final := range []string{"proxy", "direct"} {
		config := `{"inbounds":[{"type":"tun","stack":"mixed","address":["192.0.2.1/30","2001:db8::1/126"]},{"type":"mixed","listen_port":2080}],"route":{"final":"` + final + `"},"outbounds":[{"type":"direct","tag":"example"}]}`
		prepared, err := preparePlatformConfig(config, true)
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]any
		if err := json.Unmarshal([]byte(prepared), &document); err != nil {
			t.Fatal(err)
		}
		inbounds := document["inbounds"].([]any)
		if inbounds[0].(map[string]any)["stack"] != "gvisor" {
			t.Fatal("iOS must not use mixed under includeAllNetworks")
		}
		if len(inbounds[0].(map[string]any)["address"].([]any)) != 2 {
			t.Fatal("dual-stack addresses lost")
		}
		if inbounds[1].(map[string]any)["type"] != "mixed" {
			t.Fatal("non-TUN inbound changed")
		}
		if document["route"].(map[string]any)["final"] != final {
			t.Fatal("routing policy changed")
		}
		if document["outbounds"].([]any)[0].(map[string]any)["tag"] != "example" {
			t.Fatal("outbound changed")
		}
		unchanged, err := preparePlatformConfig(config, false)
		if err != nil || unchanged != config {
			t.Fatal("desktop configuration changed")
		}
	}
}

func TestNetworkExtensionInvalidConfigNeverEchoesInput(t *testing.T) {
	_, err := preparePlatformConfig(`{"tag":"example"`, true)
	if err == nil || err.Error() != "smartcore: invalid configuration" {
		t.Fatal("expected safe config error")
	}
}
