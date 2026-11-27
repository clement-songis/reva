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

// InheritGroup gives the file at path the group of dir if dir has the setgid bit, as the
// kernel does for a file created in dir. Files the driver stages elsewhere and then links
// or renames into dir need it, or they keep the group of the staging directory.
func InheritGroup(path, dir string) error {
	di, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if di.Mode()&os.ModeSetgid == 0 {
		return nil
	}
	dirGid := int(di.Sys().(*syscall.Stat_t).Gid)
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if int(fi.Sys().(*syscall.Stat_t).Gid) == dirGid {
		return nil
	}
	return os.Lchown(path, -1, dirGid)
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
