package nbeat

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

func TestCallerBytesBoundaries(t *testing.T) {
	for _, n := range []uint64{0, 1, math.MaxInt64} {
		v := callerBytes(n)
		if v == nil || uint64(*v) != n {
			t.Fatalf("rejected %d", n)
		}
	}
	for _, n := range []uint64{math.MaxInt64 + 1, math.MaxUint64} {
		if callerBytes(n) != nil {
			t.Fatalf("overflow %d", n)
		}
	}
}

func TestScopeFailureIsUnknownAndQuiet(t *testing.T) {
	tmp := t.TempDir()
	file := filepath.Join(tmp, "not-a-directory")
	if err := os.WriteFile(file, []byte("unchanged"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"", file, filepath.Join(tmp, "missing"), "C:drive-relative", "C:\\CON", "\\\\not-a-host.invalid\\not-a-share", "\\\\?\\C:\\Windows", "\\\\.\\PhysicalDrive0", file + ":alternate"} {
		v, err := Sample(p, ref, 30)
		if err != nil || v.Status != "unknown" || v.Observation.AvailableBytes != nil {
			t.Fatalf("invalid directory not unknown: %v", err)
		}
		b, err := json.Marshal(v)
		if err != nil || bytes.Contains(b, []byte("not-a-")) {
			t.Fatal("path in report")
		}
		if _, err := Project(b, ref, time.Unix(v.Observation.ObservedAt, 0)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBusyDirectoryIsUnknown(t *testing.T) {
	dir := t.TempDir()
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Hold a legitimate FILE_ADD_FILE handle without creating any file.
	h, err := syscall.CreateFile(p, 0x2, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE, nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		t.Fatal(err)
	}
	held := available(dir)
	syscall.CloseHandle(h)
	if held != nil {
		t.Fatal("could not prove stable selection")
	}
	if available(dir) == nil {
		t.Fatal("released directory was not measurable")
	}
}

// Independent native reference: the caller-available allocation-unit count,
// not the per-volume-free count. This reference never enters the shipping CLI.
func referenceCaller(h syscall.Handle) (uint64, bool) {
	name, _ := syscall.UTF16PtrFromString("ntdll.dll")
	mod, _, _ := systemKernel.NewProc("GetModuleHandleW").Call(uintptr(unsafe.Pointer(name)))
	if mod == 0 {
		return 0, false
	}
	addr, err := syscall.GetProcAddress(syscall.Handle(mod), "NtQueryVolumeInformationFile")
	if err != nil {
		return 0, false
	}
	var ios [2]uintptr
	var units struct {
		total, caller, actual int64
		sectors, bytes        uint32
	}
	status, _, _ := syscall.SyscallN(addr, uintptr(h), uintptr(unsafe.Pointer(&ios[0])), uintptr(unsafe.Pointer(&units)), unsafe.Sizeof(units), 7)
	if status != 0 || ios[0] != 0 || ios[1] != unsafe.Sizeof(units) || units.caller < 0 || units.bytes == 0 || units.sectors == 0 {
		return 0, false
	}
	return uint64(units.caller) * uint64(units.bytes) * uint64(units.sectors), true
}

func TestActualCallerCapacityAndProjection(t *testing.T) {
	dir := t.TempDir()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	raw, err := f.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	oracle := func() uint64 {
		var n uint64
		var ok bool
		if err := raw.Control(func(h uintptr) { n, ok = referenceCaller(syscall.Handle(h)) }); err != nil || !ok {
			t.Fatal("reference was unavailable")
		}
		return n
	}
	// Capacity changes with unrelated activity. Compare only an unchanged bracket,
	// never accept a tolerance or substitute volume-wide free bytes.
	for i := 0; i < 40; i++ {
		a := oracle()
		v, err := Sample(dir, ref, 30)
		b := oracle()
		if a != b {
			continue
		}
		if err != nil || v.Status != "fresh" || v.Observation.AvailableBytes == nil || uint64(*v.Observation.AvailableBytes) != a {
			t.Fatalf("stable independent reading differs")
		}
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(dir)) {
			t.Fatal("exposed local path")
		}
		for _, q := range []struct {
			r    string
			ts   int64
			want string
		}{{ref, v.Observation.ObservedAt, "fresh"}, {ref, v.Observation.ExpiresAt, "stale"}, {"11111111111111111111111111111111", v.Observation.ObservedAt, "unknown"}} {
			got, err := Project(data, q.r, time.Unix(q.ts, 0))
			if err != nil || got.Status != q.want {
				t.Fatalf("unexpected projection %q", got.Status)
			}
		}
		e, err := os.ReadDir(dir)
		if err != nil || len(e) != 0 {
			t.Fatal("observation changed selected directory")
		}
		return
	}
	t.Fatal("no stable comparison window; do not claim equality")
}
