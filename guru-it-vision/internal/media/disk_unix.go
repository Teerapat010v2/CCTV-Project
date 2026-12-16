//go:build !windows

package media

import (
	"os"
	"syscall"
)

// statDisk returns total and available bytes of the filesystem holding dir.
func statDisk(dir string) (total, free uint64, err error) {
	var s syscall.Statfs_t
	if err = syscall.Statfs(dir, &s); err != nil {
		return 0, 0, err
	}
	bs := uint64(s.Bsize)
	return uint64(s.Blocks) * bs, uint64(s.Bavail) * bs, nil
}

// onSameDeviceAsRoot reports whether dir lives on the same device as "/".
func onSameDeviceAsRoot(dir string) (bool, error) {
	a, err := os.Stat(dir)
	if err != nil {
		return false, err
	}
	b, err := os.Stat("/")
	if err != nil {
		return false, err
	}
	sa, ok1 := a.Sys().(*syscall.Stat_t)
	sb, ok2 := b.Sys().(*syscall.Stat_t)
	if !ok1 || !ok2 {
		return false, nil
	}
	return uint64(sa.Dev) == uint64(sb.Dev), nil
}
