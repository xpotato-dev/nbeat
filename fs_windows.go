package nbeat

import (
	"math"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"
)

// kernel32.dll is a Go-standard, system-only DLL (syscall's Windows DLL table).
var systemKernel = syscall.NewLazyDLL("kernel32.dll")
var getDriveType = systemKernel.NewProc("GetDriveTypeW")
var finalPath = systemKernel.NewProc("GetFinalPathNameByHandleW")
var freeBytes = systemKernel.NewProc("GetDiskFreeSpaceExW")
var volumeGUID = regexp.MustCompile("(?i)^" + regexp.QuoteMeta("\\\\?\\Volume{") +
	"[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}" + regexp.QuoteMeta("}\\") + "$")

func callerBytes(n uint64) *int64 {
	if n > math.MaxInt64 {
		return nil
	}
	v := int64(n)
	return &v
}

func localPath(path string) (string, string, bool) {
	if path == "" || strings.IndexByte(path, 0) >= 0 {
		return "", "", false
	}
	path = filepath.FromSlash(path)
	if !filepath.IsAbs(path) && !filepath.IsLocal(path) {
		return "", "", false
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return "", "", false
	}
	vol := filepath.VolumeName(full)
	if len(vol) != 2 || vol[1] != ':' || (vol[0] < 'A' || vol[0] > 'Z') && (vol[0] < 'a' || vol[0] > 'z') {
		return "", "", false
	}
	root := vol + "\\"
	if !strings.HasPrefix(full, root) {
		return "", "", false
	}
	part := strings.TrimPrefix(full, root)
	if part != "" {
		if !filepath.IsLocal(part) || strings.ContainsAny(part, ":*?\"<>|") || strings.Count(part, "\\") >= 64 {
			return "", "", false
		}
		for _, c := range strings.Split(part, "\\") {
			if c == "" || c != strings.TrimRight(c, " .") {
				return "", "", false
			}
		}
	}
	return root, part, true
}

func fixedDrive(p *uint16) bool {
	v, _, _ := getDriveType.Call(uintptr(unsafe.Pointer(p)))
	return v == 3 // DRIVE_FIXED only, not UNC, network drive letters, removable drives or unrecognized media.
}

func holdDirectory(path string) (syscall.Handle, bool) {
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return syscall.InvalidHandle, false
	}
	// Hold each directory against renaming/reparse changes for this short query.
	// No content or directory entries are enumerated; sharing failures are unknown.
	h, err := syscall.CreateFile(p, 0x81, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING,
		syscall.FILE_FLAG_BACKUP_SEMANTICS|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return syscall.InvalidHandle, false
	}
	var info syscall.ByHandleFileInformation
	const reparseOfflineRecall = syscall.FILE_ATTRIBUTE_REPARSE_POINT | 0x1000 | 0x40000 | 0x400000
	if syscall.GetFileInformationByHandle(h, &info) != nil || info.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY == 0 || info.FileAttributes&reparseOfflineRecall != 0 {
		syscall.CloseHandle(h)
		return syscall.InvalidHandle, false
	}
	return h, true
}

func available(path string) *int64 {
	root, part, ok := localPath(path)
	if !ok {
		return nil
	}
	if getDriveType.Find() != nil || finalPath.Find() != nil || freeBytes.Find() != nil {
		return nil
	}
	p, _ := syscall.UTF16PtrFromString(root)
	if !fixedDrive(p) {
		return nil
	}
	h, ok := holdDirectory(root)
	if !ok {
		return nil
	}
	held := []syscall.Handle{h}
	defer func() {
		for i := len(held) - 1; i >= 0; i-- {
			syscall.CloseHandle(held[i])
		}
	}()
	// A local volume GUID comes from the opened root handle, not the caller.
	// Use that name through the rest of the lookup instead of resolving a drive letter twice.
	var buf [128]uint16
	n, _, _ := finalPath.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 1) // VOLUME_NAME_GUID
	if n == 0 || n >= uintptr(len(buf)) {
		return nil
	}
	bound := syscall.UTF16ToString(buf[:n])
	if !volumeGUID.MatchString(bound) {
		return nil
	}
	p, _ = syscall.UTF16PtrFromString(bound)
	if !fixedDrive(p) {
		return nil
	}
	if part != "" {
		for _, component := range strings.Split(part, "\\") {
			bound = strings.TrimRight(bound, "\\") + "\\" + component
			child, ok := holdDirectory(bound)
			if !ok {
				return nil
			}
			held = append(held, child)
		}
	}
	p, err := syscall.UTF16PtrFromString(bound)
	if err != nil {
		return nil
	}
	var caller uint64
	// Only lpFreeBytesAvailableToCaller. Do not request volume capacity or the
	// machine-wide free count; those differ under per-user quotas.
	success, _, _ := freeBytes.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&caller)), 0, 0)
	if success == 0 {
		return nil
	}
	return callerBytes(caller)
}
