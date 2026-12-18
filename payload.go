package queuego

import (
	"encoding/json"
	"time"
)

type jobPayload struct {
	ID           string
	Name         string
	Data         []byte
	BatchID      string
	DispatchedAt time.Time
}

// parsePayload reads the few keys the tracker needs from a queued job's JSON.
// The payload format belongs to the framework, so every key is optional but
// the ID.
func parsePayload(data []byte) (jobPayload, bool) {
	var raw struct {
		ID           string          `json:"id"`
		Job          string          `json:"job"`
		Data         json.RawMessage `json:"data"`
		DispatchedAt int64           `json:"dispatched_at"`
		Batch        string          `json:"batch"`
	}
	if json.Unmarshal(data, &raw) != nil || raw.ID == "" {
		return jobPayload{}, false
	}
	p := jobPayload{ID: raw.ID, Name: raw.Job, Data: raw.Data, BatchID: raw.Batch}
	if raw.DispatchedAt != 0 {
		p.DispatchedAt = time.Unix(raw.DispatchedAt, 0)
	}

	return p, true
}
