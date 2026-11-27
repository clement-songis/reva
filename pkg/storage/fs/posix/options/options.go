// Copyright 2018-2024 CERN
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.
//
// In applying this license, CERN does not waive the privileges and immunities
// granted to it by virtue of its status as an Intergovernmental Organization
// or submit itself to any jurisdiction.

package options

import (
	"fmt"
	"os"
	"strconv"
	"time"

	"github.com/go-viper/mapstructure/v2"
	decomposedoptions "github.com/opencloud-eu/reva/v3/pkg/storage/pkg/decomposedfs/options"
	"github.com/pkg/errors"
)

type Options struct {
	decomposedoptions.Options

	UseSpaceGroups bool `mapstructure:"use_space_groups"`

	// FileMode and DirMode are the octal permission bits files and directories are created
	// with in the spaces, e.g. "0640" and "0750". The process umask and default ACLs apply
	// on top, as for any open(2) and mkdir(2): "0666" and "0777" leave it all to them.
	// Internal data (metadata, locks, revisions, upload staging) stays private to the driver.
	FileMode string `mapstructure:"file_mode"`
	DirMode  string `mapstructure:"dir_mode"`
	// FilePerm and DirPerm are FileMode and DirMode parsed by New.
	FilePerm os.FileMode `mapstructure:"-"`
	DirPerm  os.FileMode `mapstructure:"-"`

	// UseSpaceOwners hands the items the driver creates in a space over to the owner of the
	// space root directory, and new personal space roots over to the uid_number and
	// gid_number of their owner. Needs CAP_CHOWN, see OWNERSHIP.md.
	UseSpaceOwners bool `mapstructure:"use_space_owners"`

	// AdoptExistingSpaceRoots uses the directory of a new space as its root when it exists
	// already, e.g. a Unix home, instead of failing, and assimilates its content.
	AdoptExistingSpaceRoots bool `mapstructure:"adopt_existing_space_roots"`

	ScanDebounceDelay time.Duration `mapstructure:"scan_debounce_delay"`

	// Allows generating revisions from changes done to the local storage.
	// Note: This basically doubles the number of bytes stored on disk because
	// a copy of the current version of a file is kept available for generating
	// a revision when the file is changed.
	EnableFSRevisions bool `mapstructure:"enable_fs_revisions"`

	ScanFS                   bool   `mapstructure:"scan_fs"`
	WatchFS                  bool   `mapstructure:"watch_fs"`
	WatchType                string `mapstructure:"watch_type"`
	WatchPath                string `mapstructure:"watch_path"`
	WatchRoot                string `mapstructure:"watch_root"` // base directory for the watch. events will be considered relative to this path
	WatchNotificationBrokers string `mapstructure:"watch_notification_brokers"`

	NatsWatcher NatsWatcherConfig `mapstructure:"natswatcher"`

	// InotifyWatcher specific options
	InotifyStatsFrequency time.Duration `mapstructure:"inotify_stats_frequency"`
}

// NatsWatcherConfig is the configuration needed for a NATS watcher event stream.
type NatsWatcherConfig struct {
	Endpoint             string        `mapstructure:"address"`
	Cluster              string        `mapstructure:"clusterID"`
	Stream               string        `mapstructure:"stream"`
	Durable              string        `mapstructure:"durable-name"`
	TLSInsecure          bool          `mapstructure:"tls-insecure"`
	TLSRootCACertificate string        `mapstructure:"tls-root-ca-cert"`
	EnableTLS            bool          `mapstructure:"enable-tls"`
	AuthUsername         string        `mapstructure:"username"`
	AuthPassword         string        `mapstructure:"password"`
	MaxAckPending        int           `mapstructure:"max-ack-pending"`
	AckWait              time.Duration `mapstructure:"ack-wait"`
}

// New returns a new Options instance for the given configuration
func New(m map[string]interface{}) (*Options, error) {
	// default to hybrid metadatabackend for posixfs
	if _, ok := m["metadata_backend"]; !ok {
		m["metadata_backend"] = "hybrid"
	}
	if _, ok := m["scan_debounce_delay"]; !ok {
		m["scan_debounce_delay"] = 10 * time.Millisecond
	}
	if v, ok := m["file_mode"]; !ok || v == "" {
		m["file_mode"] = "0600"
	}
	if v, ok := m["dir_mode"]; !ok || v == "" {
		m["dir_mode"] = "0700"
	}
	if _, ok := m["inotify_stats_frequency"]; !ok {
		m["inotify_stats_frequency"] = 5 * time.Minute
	}

	o := &Options{}
	if err := mapstructure.Decode(m, o); err != nil {
		err = errors.Wrap(err, "error decoding conf")
		return nil, err
	}

	var err error
	if o.FilePerm, err = parsePerm("file_mode", o.FileMode); err != nil {
		return nil, err
	}
	if o.DirPerm, err = parsePerm("dir_mode", o.DirMode); err != nil {
		return nil, err
	}

	do, err := decomposedoptions.New(m)
	if err != nil {
		return nil, err
	}
	o.Options = *do

	return o, nil
}

// parsePerm parses an octal permission string. Only the permission bits are accepted: the
// kernel ignores setuid, setgid and sticky in open(2) and mkdir(2), and a new directory
// inherits setgid from its parent anyway.
func parsePerm(name, value string) (os.FileMode, error) {
	perm, err := strconv.ParseUint(value, 8, 32)
	if err != nil {
		return 0, fmt.Errorf("invalid %s %q: not an octal mode", name, value)
	}
	if perm&^0o777 != 0 {
		return 0, fmt.Errorf("invalid %s %q: only the permission bits 0777 are allowed", name, value)
	}
	return os.FileMode(perm), nil
}
