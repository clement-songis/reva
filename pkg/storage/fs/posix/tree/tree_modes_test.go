// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package tree_test

import (
	"os"
	"path/filepath"
	"syscall"

	provider "github.com/cs3org/go-cs3apis/cs3/storage/provider/v1beta1"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Creation modes", func() {
	var subtree string

	ref := func(path string) *provider.Reference {
		return &provider.Reference{ResourceId: non_watching_env.SpaceRootRes, Path: subtree + path}
	}

	mode := func(path string) os.FileMode {
		fi, err := os.Stat(path)
		Expect(err).ToNot(HaveOccurred())
		return fi.Mode() & (os.ModePerm | os.ModeSetgid)
	}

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

	initNewNode := func(path string) string {
		n, err := non_watching_env.Lookup.NodeFromResource(non_watching_env.Ctx, ref(path))
		Expect(err).ToNot(HaveOccurred())
		unlock, err := non_watching_env.Tree.InitNewNode(non_watching_env.Ctx, n, 0)
		Expect(err).ToNot(HaveOccurred())
		Expect(unlock()).To(Succeed())
		return filepath.Join(n.ParentPath(), n.Name)
	}

	BeforeEach(func() {
		old := syscall.Umask(0o022)
		DeferCleanup(func() { syscall.Umask(old) })

		var err error
		subtree, err = generateRandomString(10)
		Expect(err).ToNot(HaveOccurred())
		subtree = "/" + subtree
	})

	It("keeps directories and files private by default", func() {
		dir := createDir("")
		file := touch("/file")

		Expect(mode(dir)).To(Equal(os.FileMode(0o700)))
		Expect(mode(file)).To(Equal(os.FileMode(0o600)))
	})

	Context("with file_mode and dir_mode", func() {
		BeforeEach(func() {
			o := non_watching_env.Options
			filePerm, dirPerm := o.FilePerm, o.DirPerm
			o.FilePerm, o.DirPerm = 0o664, 0o775
			DeferCleanup(func() { o.FilePerm, o.DirPerm = filePerm, dirPerm })
		})

		It("creates directories and files with them, minus the umask", func() {
			dir := createDir("")
			file := touch("/file")
			upload := initNewNode("/upload")

			Expect(mode(dir)).To(Equal(os.FileMode(0o755)))
			Expect(mode(file)).To(Equal(os.FileMode(0o644)))
			Expect(mode(upload)).To(Equal(os.FileMode(0o644)))
		})

		It("keeps the setgid bit of the parent on new directories", func() {
			parent := createDir("")
			Expect(os.Chmod(parent, 0o770|os.ModeSetgid)).To(Succeed())

			Expect(mode(createDir("/inherited"))).To(Equal(0o755 | os.ModeSetgid))
		})
	})
})
