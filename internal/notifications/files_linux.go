package notifications

import (
	"os"
	"path/filepath"
	"syscall"
)

func rootOwned(info os.FileInfo) bool {
	stat, ok := info.Sys().(*syscall.Stat_t)
	return ok && stat.Uid == 0
}

func lockQualityReceipt(path string) (func(), error) {
	if !safeDirectory(filepath.Dir(path), false) {
		return nil, Error("authority-unavailable")
	}
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0o600)
	if err != nil {
		return nil, Error("authority-unavailable")
	}
	var info syscall.Stat_t
	if syscall.Fstat(fd, &info) != nil || info.Mode&07777 != 0600 || info.Mode&syscall.S_IFMT != syscall.S_IFREG ||
		info.Uid != 0 || info.Nlink != 1 || syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB) != nil {
		_ = syscall.Close(fd)
		return nil, Error("authority-unavailable")
	}
	return func() { _ = syscall.Close(fd) }, nil
}
func openAuthority(path string) (*os.File, error) {
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), path), nil
}
