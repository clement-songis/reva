// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"os"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

// SetNewOwner gives the item at path, which the driver created elsewhere to put into dir,
// the owner it would have if the owner of the space had created it in dir, see newOwner.
// spaceRoot is "" to leave the uid alone.
func SetNewOwner(path, dir, spaceRoot string) error {
	var root *syscall.Stat_t
	if spaceRoot != "" {
		var err error
		if root, err = statT(os.Stat, spaceRoot); err != nil {
			return err
		}
	}
	parent, err := statT(os.Stat, dir)
	if err != nil {
		return err
	}
	item, err := statT(os.Lstat, path)
	if err != nil {
		return err
	}
	uid, gid := newOwner(item, parent, root)
	if uid == -1 && gid == -1 {
		return nil
	}
	return os.Lchown(path, uid, gid)
}

// newOwner returns the uid and gid to give an item created in parent, -1 for those it has
// already: the group of parent if parent has the setgid bit, as the kernel does, and with
// root set, the uid of the space root and, without the setgid bit on parent, its group. A
// space root owned by root is left out, nothing is handed over to root.
func newOwner(item, parent, root *syscall.Stat_t) (int, int) {
	uid, gid := -1, -1
	if root != nil && root.Uid != 0 {
		uid, gid = int(root.Uid), int(root.Gid)
	}
	if parent.Mode&syscall.S_ISGID != 0 {
		gid = int(parent.Gid)
	}
	if uid == int(item.Uid) {
		uid = -1
	}
	if gid == int(item.Gid) {
		gid = -1
	}
	return uid, gid
}

func statT(stat func(string) (os.FileInfo, error), path string) (*syscall.Stat_t, error) {
	fi, err := stat(path)
	if err != nil {
		return nil, err
	}
	return fi.Sys().(*syscall.Stat_t), nil
}

// processUmask returns the umask of the process. /proc/self/status has it without the
// race of unix.Umask, which sets it process-wide while it reads it.
func processUmask() os.FileMode {
	if status, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, line := range strings.Split(string(status), "\n") {
			if v, ok := strings.CutPrefix(line, "Umask:"); ok {
				if mask, err := strconv.ParseUint(strings.TrimSpace(v), 8, 32); err == nil {
					return os.FileMode(mask)
				}
			}
		}
	}
	mask := unix.Umask(0)
	unix.Umask(mask)
	return os.FileMode(mask)
}
