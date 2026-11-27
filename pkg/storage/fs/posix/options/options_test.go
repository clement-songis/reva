// Copyright 2026 OpenCloud GmbH <mail@opencloud.eu>
// SPDX-License-Identifier: Apache-2.0

package options

import (
	"os"
	"testing"
)

func TestModes(t *testing.T) {
	tests := []struct {
		name              string
		fileMode, dirMode any
		wantFile, wantDir os.FileMode
		wantErr           bool
	}{
		{name: "defaults", wantFile: 0o600, wantDir: 0o700},
		{name: "empty means default", fileMode: "", dirMode: "", wantFile: 0o600, wantDir: 0o700},
		{name: "group", fileMode: "0660", dirMode: "0770", wantFile: 0o660, wantDir: 0o770},
		{name: "without leading zero", fileMode: "644", dirMode: "755", wantFile: 0o644, wantDir: 0o755},
		{name: "not octal", fileMode: "0698", wantErr: true},
		{name: "setgid", dirMode: "2770", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := map[string]any{"root": t.TempDir()}
			if tt.fileMode != nil {
				m["file_mode"] = tt.fileMode
			}
			if tt.dirMode != nil {
				m["dir_mode"] = tt.dirMode
			}
			o, err := New(m)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got file mode %o, dir mode %o", o.FilePerm, o.DirPerm)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if o.FilePerm != tt.wantFile || o.DirPerm != tt.wantDir {
				t.Fatalf("got file mode %o, dir mode %o, want %o, %o", o.FilePerm, o.DirPerm, tt.wantFile, tt.wantDir)
			}
		})
	}
}
