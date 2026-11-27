// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package tree_test

import (
	"os"
	"path/filepath"
	"syscall"

	userpb "github.com/cs3org/go-cs3apis/cs3/identity/user/v1beta1"
	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"
	"github.com/opencloud-eu/reva/v3/pkg/errtypes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const (
	ownerUID  = 4242
	ownerGID  = 4242
	sharedGID = 4343
	otherUID  = 4444
)

// skipWithoutChown skips specs that hand items over to other uids when the process cannot,
// e.g. outside of a user namespace with several uids mapped.
func skipWithoutChown(dir string) {
	probe := filepath.Join(dir, ".chown-probe")
	Expect(os.WriteFile(probe, nil, 0600)).To(Succeed())
	defer os.Remove(probe)
	if err := os.Lchown(probe, ownerUID, sharedGID); err != nil {
		Skip("the process cannot give files to other uids: " + err.Error())
	}
}

func owner(path string) (uint32, uint32) {
	fi, err := os.Lstat(path)
	Expect(err).ToNot(HaveOccurred())
	st := fi.Sys().(*syscall.Stat_t)
	return st.Uid, st.Gid
}

var _ = Describe("Space owners", func() {
	var (
		subtree   string
		spaceRoot string
	)

	ref := func(path string) *provider.Reference {
		return &provider.Reference{ResourceId: non_watching_env.SpaceRootRes, Path: subtree + path}
	}

	BeforeEach(func() {
		spaceRoot = filepath.Join(non_watching_env.Root, "users", non_watching_env.Owner.Username)
		skipWithoutChown(spaceRoot)

		var err error
		subtree, err = generateRandomString(10)
		Expect(err).ToNot(HaveOccurred())
		subtree = "/" + subtree

		o := non_watching_env.Options
		o.UseSpaceOwners = true
		DeferCleanup(func() { o.UseSpaceOwners = false })

		uid, gid := owner(spaceRoot)
		Expect(os.Lchown(spaceRoot, ownerUID, ownerGID)).To(Succeed())
		DeferCleanup(func() { Expect(os.Lchown(spaceRoot, int(uid), int(gid))).To(Succeed()) })
	})

	createDir := func(path string) string {
		n, err := non_watching_env.Lookup.NodeFromResource(non_watching_env.Ctx, ref(path))
		Expect(err).ToNot(HaveOccurred())
		Expect(non_watching_env.Tree.CreateDir(non_watching_env.Ctx, n)).To(Succeed())
		return filepath.Join(n.ParentPath(), n.Name)
	}

	touch := func(path string) string {
		n, err := non_watching_env.Lookup.NodeFromResource(non_watching_env.Ctx, ref(path))
		Expect(err).ToNot(HaveOccurred())
		Expect(non_watching_env.Tree.TouchFile(non_watching_env.Ctx, n, false, "")).To(Succeed())
		return filepath.Join(n.ParentPath(), n.Name)
	}

	It("hands new directories and files over to the owner of the space root", func() {
		dir := createDir("")
		file := touch("/file")

		n, err := non_watching_env.Lookup.NodeFromResource(non_watching_env.Ctx, ref("/upload"))
		Expect(err).ToNot(HaveOccurred())
		unlock, err := non_watching_env.Tree.InitNewNode(non_watching_env.Ctx, n, 0)
		Expect(err).ToNot(HaveOccurred())
		Expect(unlock()).To(Succeed())
		upload := filepath.Join(n.ParentPath(), n.Name)

		for _, path := range []string{dir, file, upload} {
			uid, gid := owner(path)
			Expect(uid).To(BeEquivalentTo(ownerUID), path)
			Expect(gid).To(BeEquivalentTo(ownerGID), path)
		}
	})

	It("keeps the group of a setgid parent", func() {
		dir := createDir("")
		Expect(os.Lchown(dir, ownerUID, sharedGID)).To(Succeed())
		Expect(os.Chmod(dir, 0o770|os.ModeSetgid)).To(Succeed())

		for _, path := range []string{createDir("/sub"), touch("/file")} {
			uid, gid := owner(path)
			Expect(uid).To(BeEquivalentTo(ownerUID), path)
			Expect(gid).To(BeEquivalentTo(sharedGID), path)
		}
	})

	It("leaves items to the service account when the space root belongs to root", func() {
		Expect(os.Lchown(spaceRoot, 0, 0)).To(Succeed())
		file := touch("/file")
		uid, _ := owner(file)
		Expect(uid).To(BeEquivalentTo(os.Geteuid()))
	})
})

var _ = Describe("Space roots", func() {
	var personalRoot string

	user := func(uid int64) *userpb.User {
		return &userpb.User{Username: "unix", UidNumber: uid, GidNumber: ownerGID}
	}

	BeforeEach(func() {
		personalRoot = filepath.Join(non_watching_env.Root, "users")
		skipWithoutChown(personalRoot)

		o := non_watching_env.Options
		o.UseSpaceOwners = true
		DeferCleanup(func() { o.UseSpaceOwners, o.AdoptExistingSpaceRoots = false, false })
	})

	newPath := func() string {
		name, err := generateRandomString(10)
		Expect(err).ToNot(HaveOccurred())
		path := filepath.Join(personalRoot, name)
		DeferCleanup(func() { _ = os.RemoveAll(path) })
		return path
	}

	It("hands a new space root over to the uid and gid numbers of its owner", func() {
		path := newPath()
		done, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(ownerUID))
		Expect(err).ToNot(HaveOccurred())
		Expect(done).To(BeNil())
		uid, gid := owner(path)
		Expect(uid).To(BeEquivalentTo(ownerUID))
		Expect(gid).To(BeEquivalentTo(ownerGID))
	})

	It("leaves the space root of an owner without uid number to the service account", func() {
		path := newPath()
		_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(0))
		Expect(err).ToNot(HaveOccurred())
		uid, _ := owner(path)
		Expect(uid).To(BeEquivalentTo(os.Geteuid()))
	})

	It("refuses an existing directory by default", func() {
		path := newPath()
		Expect(os.Mkdir(path, 0o700)).To(Succeed())
		_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(ownerUID))
		Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
	})

	Context("with adopt_existing_space_roots", func() {
		BeforeEach(func() {
			non_watching_env.Options.AdoptExistingSpaceRoots = true
		})

		It("adopts an existing directory of the owner", func() {
			path := newPath()
			Expect(os.Mkdir(path, 0o700)).To(Succeed())
			Expect(os.Lchown(path, ownerUID, ownerGID)).To(Succeed())
			done, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(ownerUID))
			Expect(err).ToNot(HaveOccurred())
			Expect(done).ToNot(BeNil())
		})

		It("refuses the directory of another uid", func() {
			path := newPath()
			Expect(os.Mkdir(path, 0o700)).To(Succeed())
			Expect(os.Lchown(path, otherUID, ownerGID)).To(Succeed())
			_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(ownerUID))
			Expect(err).To(BeAssignableToTypeOf(errtypes.PermissionDenied("")))
		})

		It("refuses a directory that is a space root already", func() {
			_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx,
				filepath.Join(personalRoot, non_watching_env.Owner.Username), user(0))
			Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
		})

		It("refuses a file", func() {
			path := newPath()
			Expect(os.WriteFile(path, nil, 0o600)).To(Succeed())
			_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, user(0))
			Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
		})
	})
})
