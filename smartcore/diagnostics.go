package smartcore

import "encoding/json"

// Diagnostics exports only engine state and aggregate byte counters.
// Addresses, domains, individual flows and configurations never cross this API.
func (e *Engine) Diagnostics() string {
	e.access.Lock()
	defer e.access.Unlock()
	result := map[string]any{"running": e.server != nil}
	if e.server == nil {
		data, _ := json.Marshal(result)
		return string(data)
	}
	instance := e.server.Instance()
	if instance == nil || instance.TrafficManager() == nil {
		result["trackingAvailable"] = false
		data, _ := json.Marshal(result)
		return string(data)
	}
	manager := instance.TrafficManager()
	// Clear closed-flow metadata while retaining aggregate traffic totals.
	manager.Clear()
	up, down := manager.Total()
	result["trackingAvailable"] = true
	result["uploaded"] = up
	result["downloaded"] = down
	data, _ := json.Marshal(result)
	return string(data)
}
