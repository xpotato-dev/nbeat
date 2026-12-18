package nbeat

import (
	"math"
	"syscall"
)

func available(path string) *int64 {
	fd, err := syscall.Open(path, syscall.O_CLOEXEC|syscall.O_DIRECTORY|syscall.O_RDONLY, 0)
	if err != nil {
		return nil
	}
	defer syscall.Close(fd)
	var fs syscall.Statfs_t
	if syscall.Fstatfs(fd, &fs) != nil || fs.Frsize <= 0 ||
		uint64(fs.Bavail) > uint64(math.MaxInt64)/uint64(fs.Frsize) {
		return nil
	}
	v := int64(uint64(fs.Bavail) * uint64(fs.Frsize))
	return &v
}
