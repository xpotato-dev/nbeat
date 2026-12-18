package nbeat

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"
)

const ref = "00000000000000000000000000000000"

func fixture(t *testing.T, available *int64) []byte {
	t.Helper()
	b, err := json.Marshal(Result{Observation{Schema, "selected-local", ref, 20, 50, available}, "fresh"})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestProject(t *testing.T) {
	zero := int64(0)
	for _, tc := range []struct {
		ref, status string
		now         int64
		bytes       *int64
	}{
		{ref, "fresh", 20, &zero}, {ref, "unknown", 20, nil},
		{ref, "fresh", 49, &zero}, {ref, "stale", 50, &zero}, {ref, "unknown", 19, &zero},
		{"11111111111111111111111111111111", "unknown", 20, &zero},
	} {
		got, err := Project(fixture(t, tc.bytes), tc.ref, time.Unix(tc.now, 0))
		if err != nil || got.Status != tc.status ||
			(got.Observation.AvailableBytes == nil) != (tc.bytes == nil) {
			t.Fatalf("status=%q want %q err=%v", got.Status, tc.status, err)
		}
	}
}

func TestStrict(t *testing.T) {
	b := fixture(t, nil)
	for _, raw := range [][]byte{
		append(bytes.Clone(b), '0'),
		append(bytes.Clone(b), bytes.Repeat([]byte(" "), MaxWire)...),
		bytes.Replace(b, []byte(`"status":`), []byte(`"extra":0,"status":`), 1),
		bytes.Replace(b, []byte(`"status":`), []byte(`"\u0073tatus":"fresh","status":`), 1),
		bytes.Replace(b, []byte(`"observed_at":20`), []byte(`"observed_at":null`), 1),
		bytes.Replace(b, []byte(`"scope":"selected-local"`), []byte(`"scope":"selected-local","scope":"selected-local"`), 1),
		bytes.Replace(b, []byte(`,"available_bytes":null`), nil, 1),
	} {
		if _, err := Project(raw, ref, time.Unix(20, 0)); err == nil {
			t.Fatalf("invalid wire accepted (%d bytes)", len(raw))
		}
	}
}

// Renaming the module and CLI must not break existing result consumers.
func TestStableWireSchema(t *testing.T) {
	if Schema != "endpoint-observation.capacity.v1" {
		t.Fatalf("unexpected schema: %q", Schema)
	}
}
