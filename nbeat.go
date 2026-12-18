package nbeat

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

const Schema = "endpoint-observation.capacity.v1"
const MaxWire = 8192

var invalid = errors.New("invalid observation")
var scopePattern = regexp.MustCompile("^[0-9a-f]{32}$")

type Observation struct {
	Schema         string `json:"schema"`
	Scope          string `json:"scope"`
	ScopeRef       string `json:"scope_ref"`
	ObservedAt     int64  `json:"observed_at"`
	ExpiresAt      int64  `json:"expires_at"`
	AvailableBytes *int64 `json:"available_bytes"`
}
type Result struct {
	Observation Observation `json:"observation"`
	Status      string      `json:"status"`
}

func (o Observation) valid() bool {
	return o.Schema == Schema && o.Scope == "selected-local" &&
		scopePattern.MatchString(o.ScopeRef) && o.ObservedAt >= 0 &&
		o.ExpiresAt > o.ObservedAt && o.ExpiresAt-o.ObservedAt <= 3600 &&
		(o.AvailableBytes == nil || *o.AvailableBytes >= 0)
}

// Project checks the wire and recomputes freshness, ignoring the sender's
// status hint. expectedScopeRef must come from the caller's selected scope.
func Project(raw []byte, expectedScopeRef string, now time.Time) (Result, error) {
	if len(raw) > MaxWire {
		return Result{}, invalid
	}
	top, err := fields(raw, "observation", "status")
	if err != nil {
		return Result{}, invalid
	}
	var hint string
	if json.Unmarshal(top["status"], &hint) != nil ||
		(hint != "fresh" && hint != "stale" && hint != "unknown") {
		return Result{}, invalid
	}
	rec, err := fields(top["observation"], "schema", "scope", "scope_ref",
		"observed_at", "expires_at", "available_bytes")
	if err != nil ||
		bytes.Equal(rec["observed_at"], []byte("null")) ||
		bytes.Equal(rec["expires_at"], []byte("null")) {
		return Result{}, invalid
	}
	var o Observation
	if json.Unmarshal(top["observation"], &o) != nil || !o.valid() {
		return Result{}, invalid
	}
	return Result{o, o.classify(expectedScopeRef, now.Unix())}, nil
}

func (o Observation) classify(ref string, now int64) string {
	if o.ScopeRef != ref || o.AvailableBytes == nil || now < o.ObservedAt {
		return "unknown"
	}
	if now >= o.ExpiresAt {
		return "stale"
	}
	return "fresh"
}

func fields(raw []byte, keys ...string) (map[string]json.RawMessage, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return nil, invalid
	}
	allowed := make(map[string]bool, len(keys))
	for _, k := range keys {
		allowed[k] = true
	}
	m := make(map[string]json.RawMessage, len(keys))
	for d.More() {
		tok, err := d.Token()
		k, ok := tok.(string)
		if err != nil || !ok || !allowed[k] || m[k] != nil {
			return nil, invalid
		}
		var v json.RawMessage
		if d.Decode(&v) != nil {
			return nil, invalid
		}
		m[k] = v
	}
	if tok, err := d.Token(); err != nil || tok != json.Delim('}') || len(m) != len(allowed) {
		return nil, invalid
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, invalid
	}
	return m, nil
}

// Sample measures the selected directory; failures are encoded as null.
func Sample(path, scopeRef string, ttlSeconds int64) (Result, error) {
	t := time.Now().Unix()
	o := Observation{Schema, "selected-local", scopeRef, t, t + ttlSeconds, nil}
	if ttlSeconds < 1 || ttlSeconds > 3600 || !o.valid() {
		return Result{}, invalid
	}
	o.AvailableBytes = available(path)
	return Result{o, o.classify(scopeRef, time.Now().Unix())}, nil
}
