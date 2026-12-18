package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const legacyFixtureRef = "00000000000000000000000000000000"

// TestLegacyCLIProcess exercises the real main, including exact exit codes,
// while TestLegacyCLIGolden supplies only synthetic inputs.
func TestLegacyCLIProcess(t *testing.T) {
	if len(os.Args) < 3 || os.Args[2] != "--" {
		return
	}
	os.Args = append([]string{os.Args[0]}, os.Args[3:]...)
	main()
	os.Exit(0)
}

func TestLegacyCLIGolden(t *testing.T) {
	// The file system probe has no real input: this path is never created.
	absent := filepath.Join(t.TempDir(), "absent-legacy-fixture")
	sample := []string{"--scope-ref", legacyFixtureRef, absent}
	legacyUsage := "usage: observe --scope-ref REF [--ttl SECONDS] PATH\n"
	usage := strings.Replace(legacyUsage, "observe ", "nbeat ", 1)
	for _, tc := range []struct {
		name string
		args []string
		code int
		err  string
	}{
		{"unknown-sample", sample, 0, ""},
		{"missing-path", nil, 2, usage},
		{"unknown-flag", []string{"--fixture-flag", absent}, 2, usage},
		{"partial-scope", []string{"--scope-ref", legacyFixtureRef[:31], absent}, 2, "invalid observation parameters\n"},
		{"zero-ttl", []string{"--scope-ref", legacyFixtureRef, "--ttl", "0", absent}, 2, "invalid observation parameters\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"-test.run=^TestLegacyCLIProcess$", "--"}, tc.args...)
			cmd := exec.Command(os.Args[0], args...)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			code := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			if code != tc.code || stderr.String() != tc.err {
				t.Fatalf("exit=%d stderr=%q, want exit=%d stderr=%q", code, stderr.String(), tc.code, tc.err)
			}
			if code != 0 {
				if len(stdout) != 0 {
					t.Fatalf("invalid input produced stdout: %q", stdout)
				}
				return
			}
			var times struct {
				Observation struct {
					ObservedAt int64 `json:"observed_at"`
					ExpiresAt  int64 `json:"expires_at"`
				} `json:"observation"`
			}
			if err := json.Unmarshal(stdout, &times); err != nil {
				t.Fatal(err)
			}
			observed, expiry := times.Observation.ObservedAt, times.Observation.ExpiresAt
			if observed <= 0 || expiry-observed != 30 {
				t.Fatalf("observed_at=%d expires_at=%d", observed, expiry)
			}
			// Only the two generated timestamps vary from the legacy wire.
			want := fmt.Sprintf(`{"observation":{"schema":"endpoint-observation.capacity.v1","scope":"selected-local","scope_ref":"%s","observed_at":%d,"expires_at":%d,"available_bytes":null},"status":"unknown"}`+"\n", legacyFixtureRef, observed, expiry)
			if string(stdout) != want {
				t.Fatalf("legacy JSON changed: got %q, want %q", stdout, want)
			}
		})
	}
}
