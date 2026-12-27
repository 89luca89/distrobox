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

package executable //nolint:testpackage // tests the unexported unresolved

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUnresolved(t *testing.T) {
	root := t.TempDir()
	versioned := filepath.Join(root, "store", "2.0.0", "bin")
	stable := filepath.Join(root, "bin")
	other := filepath.Join(root, "other")
	for _, dir := range []string{versioned, stable, other} {
		require.NoError(t, os.MkdirAll(dir, 0o755))
	}

	exe := filepath.Join(versioned, "distrobox")
	require.NoError(t, os.WriteFile(exe, []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(other, "distrobox"), []byte("#!/bin/sh\n"), 0o755))
	require.NoError(t, os.Symlink("distrobox", filepath.Join(versioned, "distrobox-enter")))
	for _, name := range []string{"distrobox", "distrobox-enter"} {
		require.NoError(t, os.Symlink(filepath.Join(versioned, name), filepath.Join(stable, name)))
	}
	t.Setenv("PATH", stable)

	want := filepath.Join(stable, "distrobox")
	require.Equal(t, want, unresolved("distrobox", exe), "found on PATH")
	require.Equal(t, want, unresolved("distrobox-enter", exe), "v1 entry point")
	require.Equal(t, want, unresolved(want, exe), "absolute path")
	require.Equal(t, exe, unresolved(filepath.Join(other, "distrobox"), exe), "different file")
	require.Equal(t, exe, unresolved("missing", exe), "not on PATH")
}
