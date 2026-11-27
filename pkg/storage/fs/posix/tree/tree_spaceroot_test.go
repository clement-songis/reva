// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package tree_test

import (
	"os"
	"path/filepath"

	"github.com/opencloud-eu/reva/v3/pkg/errtypes"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Space roots", func() {
	var personalRoot string

	BeforeEach(func() {
		personalRoot = filepath.Join(non_watching_env.Root, "users")
		DeferCleanup(func() { non_watching_env.Options.AdoptExistingSpaceRoots = false })
	})

	newPath := func() string {
		name, err := generateRandomString(10)
		Expect(err).ToNot(HaveOccurred())
		path := filepath.Join(personalRoot, name)
		DeferCleanup(func() { _ = os.RemoveAll(path) })
		return path
	}

	It("creates a new space root", func() {
		path := newPath()
		done, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, nil)
		Expect(err).ToNot(HaveOccurred())
		Expect(done).To(BeNil())
		Expect(path).To(BeADirectory())
	})

	It("refuses an existing directory by default", func() {
		path := newPath()
		Expect(os.Mkdir(path, 0o700)).To(Succeed())
		_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, nil)
		Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
	})

	Context("with adopt_existing_space_roots", func() {
		BeforeEach(func() {
			non_watching_env.Options.AdoptExistingSpaceRoots = true
		})

		It("adopts an existing directory", func() {
			path := newPath()
			Expect(os.Mkdir(path, 0o700)).To(Succeed())
			done, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, nil)
			Expect(err).ToNot(HaveOccurred())
			Expect(done).ToNot(BeNil())
		})

		It("refuses a directory that is a space root already", func() {
			_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx,
				filepath.Join(personalRoot, non_watching_env.Owner.Username), nil)
			Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
		})

		It("refuses a file", func() {
			path := newPath()
			Expect(os.WriteFile(path, nil, 0o600)).To(Succeed())
			_, err := non_watching_env.Tree.CreateSpaceRoot(non_watching_env.Ctx, path, nil)
			Expect(err).To(BeAssignableToTypeOf(errtypes.AlreadyExists("")))
		})
	})
})
