// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package tree

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"

	userpb "github.com/cs3org/go-cs3apis/cs3/identity/user/v1beta1"
	"github.com/pkg/errors"

	"github.com/opencloud-eu/reva/v3/pkg/appctx"
	"github.com/opencloud-eu/reva/v3/pkg/errtypes"
)

// CreateSpaceRoot creates the root directory of a new space, see
// decomposedfs.SpaceRootCreator. With use_space_owners it hands it over to the uid_number
// and gid_number of the owner. With adopt_existing_space_roots an existing directory that
// is no space root yet becomes the root, and its content is assimilated once the root has
// its metadata.
func (t *Tree) CreateSpaceRoot(ctx context.Context, path string, owner *userpb.User) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, errors.Wrapf(err, "posixfs: error creating spaces base dir %s", filepath.Dir(path))
	}

	err := os.Mkdir(path, 0770)
	switch {
	case err == nil:
		if err := t.handOverSpaceRoot(path, owner); err != nil {
			_ = os.Remove(path)
			return nil, err
		}
		return nil, nil
	case !os.IsExist(err):
		return nil, errors.Wrapf(err, "posixfs: error creating space %s", path)
	case !t.options.AdoptExistingSpaceRoots:
		return nil, errtypes.AlreadyExists("posixfs: spaces: space already exists")
	}

	if err := t.checkAdoptable(ctx, path, owner); err != nil {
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

// handOverSpaceRoot gives a new space root the uid and gid numbers of its owner with
// use_space_owners. Owners without a uid number keep it with the service account.
func (t *Tree) handOverSpaceRoot(path string, owner *userpb.User) error {
	if !t.options.UseSpaceOwners || owner.GetUidNumber() <= 0 {
		return nil
	}
	gid := -1
	if owner.GetGidNumber() > 0 {
		gid = int(owner.GetGidNumber())
	}
	if err := os.Lchown(path, int(owner.GetUidNumber()), gid); err != nil {
		return errors.Wrapf(err, "posixfs: could not hand space root %s over to its owner", path)
	}
	return nil
}

// checkAdoptable refuses to adopt path as a space root unless it is a directory that is no
// space root yet and, with use_space_owners, belongs to the uid number of the owner.
func (t *Tree) checkAdoptable(ctx context.Context, path string, owner *userpb.User) error {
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
	if t.options.UseSpaceOwners && owner.GetUidNumber() > 0 {
		if uid := fi.Sys().(*syscall.Stat_t).Uid; int64(uid) != owner.GetUidNumber() {
			appctx.GetLogger(ctx).Error().Str("path", path).Uint32("uid", uid).Int64("owner_uid", owner.GetUidNumber()).
				Msg("refusing to adopt a directory of another user as space root")
			return errtypes.PermissionDenied(fmt.Sprintf("the directory of the space belongs to uid %d", uid))
		}
	}
	return nil
}
