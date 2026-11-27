// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package blobstore_test

import (
	"os"
	"path/filepath"
	"syscall"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	posixblobstore "github.com/opencloud-eu/reva/v3/pkg/storage/fs/posix/blobstore"
	posixhelpers "github.com/opencloud-eu/reva/v3/pkg/storage/fs/posix/testhelpers"
)

// otherGroup returns a supplementary group of the process, other than its primary one, that
// it can give its files. In a user namespace the unmapped groups are listed but unusable.
func otherGroup(dir string) (int, bool) {
	groups, err := os.Getgroups()
	if err != nil {
		return 0, false
	}
	for _, gid := range groups {
		if gid != os.Getegid() && os.Chown(dir, -1, gid) == nil {
			return gid, true
		}
	}
	return 0, false
}

var _ = Describe("Blobstore modes", func() {
	var env *posixhelpers.TestEnv

	BeforeEach(func() {
		var err error
		env, err = posixhelpers.NewTestEnv(map[string]interface{}{})
		Expect(err).ToNot(HaveOccurred())
	})

	AfterEach(func() {
		env.Cleanup()
	})

	upload := func(bs *posixblobstore.Blobstore, name string) os.FileInfo {
		n, err := env.CreateTestFile(name, "", env.SpaceRootRes.OpaqueId, env.SpaceRootRes.SpaceId, 4)
		Expect(err).ToNot(HaveOccurred())
		source := filepath.Join(env.Root, "upload-"+name)
		Expect(os.WriteFile(source, []byte("data"), 0644)).To(Succeed())
		Expect(bs.Upload(n, source, "")).To(Succeed())
		fi, err := os.Stat(n.InternalPath())
		Expect(err).ToNot(HaveOccurred())
		return fi
	}

	It("gives uploads 0600 by default, whatever mode the upload had", func() {
		bs, err := posixblobstore.New(env.Root)
		Expect(err).ToNot(HaveOccurred())
		Expect(upload(bs, "default.bin").Mode().Perm()).To(Equal(os.FileMode(0600)))
	})

	It("gives uploads the configured mode, minus the umask", func() {
		old := syscall.Umask(0o027)
		DeferCleanup(func() { syscall.Umask(old) })

		bs, err := posixblobstore.New(env.Root, posixblobstore.WithFileMode(0o666))
		Expect(err).ToNot(HaveOccurred())
		Expect(upload(bs, "shared.bin").Mode().Perm()).To(Equal(os.FileMode(0o640)))
	})

	It("gives uploads the group of a setgid parent", func() {
		spaceRoot := filepath.Join(env.Root, "users", env.Owner.Username)
		gid, ok := otherGroup(spaceRoot)
		if !ok {
			Skip("the process has no supplementary group it can give its files")
		}
		Expect(os.Chmod(spaceRoot, 0o770|os.ModeSetgid)).To(Succeed())

		bs, err := posixblobstore.New(env.Root)
		Expect(err).ToNot(HaveOccurred())
		fi := upload(bs, "group.bin")
		Expect(fi.Sys().(*syscall.Stat_t).Gid).To(BeEquivalentTo(gid))
	})

	It("hands uploads over to the owner of the space root with space owners", func() {
		spaceRoot := filepath.Join(env.Root, "users", env.Owner.Username)
		if err := os.Lchown(spaceRoot, 4242, 4242); err != nil {
			Skip("the process cannot give files to other uids: " + err.Error())
		}

		bs, err := posixblobstore.New(env.Root, posixblobstore.WithSpaceOwners(true))
		Expect(err).ToNot(HaveOccurred())
		st := upload(bs, "owned.bin").Sys().(*syscall.Stat_t)
		Expect(st.Uid).To(BeEquivalentTo(4242))
		Expect(st.Gid).To(BeEquivalentTo(4242))
	})
})
