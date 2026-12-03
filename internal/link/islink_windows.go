//go:build windows

package link

import (
	"io/fs"
	"os"
	"syscall"
)

func isLink(path string) (bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return false, err
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		return true, nil
	}
	// Since Go 1.23 (winsymlink=1), NTFS directory junctions are reported with
	// fs.ModeIrregular rather than fs.ModeSymlink. Verify both the reparse point
	// file attribute and that os.Readlink succeeds (distinguishing junctions and
	// symlinks from other reparse points such as cloud file placeholders).
	if attr, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		if attr.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			if _, readErr := os.Readlink(path); readErr == nil {
				return true, nil
			}
		}
	}
	return false, nil
}
