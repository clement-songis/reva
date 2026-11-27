// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package tree

import (
	"context"
	"os"
	"path/filepath"

	"github.com/pkg/errors"

	"github.com/opencloud-eu/reva/v3/pkg/appctx"
	"github.com/opencloud-eu/reva/v3/pkg/errtypes"
)

// CreateSpaceRoot creates the root directory of a new space, see
// decomposedfs.SpaceRootCreator. With adopt_existing_space_roots an existing directory that
// is no space root yet becomes the root, and its content is assimilated once the root has
// its metadata.
func (t *Tree) CreateSpaceRoot(ctx context.Context, path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, errors.Wrapf(err, "posixfs: error creating spaces base dir %s", filepath.Dir(path))
	}

	err := os.Mkdir(path, 0770)
	switch {
	case err == nil:
		return nil, nil
	case !os.IsExist(err):
		return nil, errors.Wrapf(err, "posixfs: error creating space %s", path)
	case !t.options.AdoptExistingSpaceRoots:
		return nil, errtypes.AlreadyExists("posixfs: spaces: space already exists")
	}

	if err := t.checkAdoptable(ctx, path); err != nil {
		return nil, err
	}
	appctx.GetLogger(ctx).Info().Str("path", path).Msg("adopting existing directory as space root")
	return func() {
		go func() {
			if err := t.WarmupIDCache(path, true, false); err != nil {
				t.log.Error().Err(err).Str("path", path).Msg("could not assimilate adopted space root")
			}
		}()
	}, nil
}

// checkAdoptable refuses to adopt path as a space root unless it is a directory that is no
// space root yet.
func (t *Tree) checkAdoptable(ctx context.Context, path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return errtypes.AlreadyExists("posixfs: spaces: space already exists")
	}
	spaceID, _, _, _, err := t.lookup.MetadataBackend().IdentifyPath(ctx, path)
	if err == nil && spaceID != "" {
		return errtypes.AlreadyExists("posixfs: spaces: space already exists")
	}
	return nil
}
