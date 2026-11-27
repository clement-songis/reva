// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package blobstore

import (
	"syscall"
	"testing"
)

func TestNewOwner(t *testing.T) {
	const (
		service = 990  // the service account the driver runs as
		user    = 1000 // the owner of the space
		users   = 100  // the primary group of the owner
		media   = 500  // the group of a shared directory
	)
	stat := func(uid, gid uint32, setgid bool) *syscall.Stat_t {
		st := &syscall.Stat_t{Uid: uid, Gid: gid, Mode: syscall.S_IFDIR | 0o770}
		if setgid {
			st.Mode |= syscall.S_ISGID
		}
		return st
	}
	item := stat(service, service, false)

	tests := []struct {
		name             string
		item             *syscall.Stat_t
		parent, root     *syscall.Stat_t
		wantUID, wantGID int
	}{
		{name: "without space owners nothing changes", item: item, parent: stat(service, service, false), wantUID: -1, wantGID: -1},
		{name: "without space owners a setgid parent gives its group", item: item, parent: stat(service, media, true), wantUID: -1, wantGID: media},
		{name: "the owner of the space root", item: item, parent: stat(user, users, false), root: stat(user, users, false), wantUID: user, wantGID: users},
		{name: "a setgid parent keeps its group", item: item, parent: stat(user, media, true), root: stat(user, users, false), wantUID: user, wantGID: media},
		{name: "a parent without setgid does not give its group", item: item, parent: stat(user, media, false), root: stat(user, users, false), wantUID: user, wantGID: users},
		{name: "nothing is handed over to root", item: item, parent: stat(0, 0, false), root: stat(0, 0, false), wantUID: -1, wantGID: -1},
		{name: "an item that has the owner already", item: stat(user, users, false), parent: stat(user, users, false), root: stat(user, users, false), wantUID: -1, wantGID: -1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uid, gid := newOwner(tt.item, tt.parent, tt.root)
			if uid != tt.wantUID || gid != tt.wantGID {
				t.Fatalf("got %d:%d, want %d:%d", uid, gid, tt.wantUID, tt.wantGID)
			}
		})
	}
}
