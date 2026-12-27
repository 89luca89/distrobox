// SPDX-License-Identifier: GPL-3.0-only
//
// This file is part of the distrobox project:
//    https://github.com/89luca89/distrobox
//
// Copyright (C) 2021 distrobox contributors
//
// distrobox is free software; you can redistribute it and/or modify it
// under the terms of the GNU General Public License version 3
// as published by the Free Software Foundation.
//
// distrobox is distributed in the hope that it will be useful, but
// WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the GNU
// General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with distrobox; if not, see <http://www.gnu.org/licenses/>.

package executable_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/internal/executable"
)

const printPathEnv = "DISTROBOX_TEST_PRINT_PATH"

// TestMain lets TestPath run this binary under different names and PATHs.
func TestMain(m *testing.M) {
	if os.Getenv(printPathEnv) == "" {
		os.Exit(m.Run())
	}

	path, err := executable.Path()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Fprint(os.Stdout, path)
}

func TestPath(t *testing.T) {
	exe, err := os.Executable()
	require.NoError(t, err)
	name := filepath.Base(exe)

	stable := t.TempDir()
	link := filepath.Join(stable, name)
	require.NoError(t, os.Symlink(exe, link))

	other := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(other, name), []byte("#!/bin/sh\n"), 0o755))

	tests := []struct {
		name  string
		argv0 string
		path  string
		want  string
	}{
		{"symlink on PATH", name, stable, link},
		{"v1 alias on PATH", "distrobox-enter", stable, link},
		{"full path, not on PATH", link, t.TempDir(), link},
		{"full path to a v1 alias", filepath.Join(stable, "distrobox-enter"), t.TempDir(), link},
		{"full path, different executable on PATH", link, other, link},
		{"different executable on PATH", name, other, exe},
		{"missing from PATH", name, t.TempDir(), exe},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), exe)
			cmd.Args = []string{tt.argv0}
			cmd.Env = []string{"PATH=" + tt.path, printPathEnv + "=1"}

			got, err := cmd.Output()
			require.NoError(t, err)
			require.Equal(t, tt.want, string(got))
		})
	}
}
