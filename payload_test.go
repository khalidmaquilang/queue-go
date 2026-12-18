package queuego

import (
	"testing"
	"time"
)

func TestParsePayload(t *testing.T) {
	p, ok := parsePayload([]byte(`{"version":1,"id":"01a","job":"app/jobs.Send","data":{"A":1},"dispatched_at":1797638400,"batch":"b1"}`))
	if !ok {
		t.Fatal("a payload with an id should parse")
	}
	if p.ID != "01a" || p.Name != "app/jobs.Send" || string(p.Data) != `{"A":1}` || p.BatchID != "b1" || !p.DispatchedAt.Equal(time.Unix(1797638400, 0)) {
		t.Fatalf("parsed %+v", p)
	}

	for _, bad := range []string{`a`, ``, `{}`, `{"job":"x"}`} {
		if _, ok := parsePayload([]byte(bad)); ok {
			t.Errorf("parsePayload(%q) should not be ok", bad)
		}
	}

	p, ok = parsePayload([]byte(`{"id":"01a"}`))
	if !ok || p.Name != "" || !p.DispatchedAt.IsZero() {
		t.Fatalf("a payload with only an id should parse bare, got %+v ok=%v", p, ok)
	}
}
