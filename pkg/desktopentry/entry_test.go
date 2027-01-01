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

package desktopentry_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/desktopentry"
)

func TestEntryPath(t *testing.T) {
	got := desktopentry.EntryPath("/data", "box")
	assert.Equal(t, filepath.Join("/data", "applications", "box.desktop"), got)
}

func TestGenerate_WritesEntry(t *testing.T) {
	base := t.TempDir()
	err := desktopentry.Generate(context.Background(), desktopentry.Options{
		ContainerName:       "mybox",
		Icon:                "custom-icon",
		DesktopEntryBaseDir: base,
		ExecutablePath:      "/usr/bin/distrobox",
		Root:                true,
	})
	require.NoError(t, err)

	content, err := os.ReadFile(desktopentry.EntryPath(base, "mybox"))
	require.NoError(t, err)
	s := string(content)
	assert.Contains(t, s, "Name=Mybox\n")
	assert.Contains(t, s, "Exec=/usr/bin/distrobox enter --root mybox\n")
	assert.Contains(t, s, "Icon=custom-icon\n")
	assert.Contains(t, s, "Exec=/usr/bin/distrobox rm --root mybox\n")
}

func TestGenerate_RequiresContainerName(t *testing.T) {
	err := desktopentry.Generate(context.Background(), desktopentry.Options{
		Icon:                "custom-icon",
		DesktopEntryBaseDir: t.TempDir(),
		ExecutablePath:      "/usr/bin/distrobox",
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing container name")
}

func TestGenerate_DefaultsToXDGDataHome(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)

	err := desktopentry.Generate(context.Background(), desktopentry.Options{
		ContainerName:  "mybox",
		Icon:           "custom-icon",
		ExecutablePath: "/usr/bin/distrobox",
	})
	require.NoError(t, err)
	assert.FileExists(t, desktopentry.EntryPath(base, "mybox"))
}

func TestGenerate_AutoIconUsesImageHint(t *testing.T) {
	base := t.TempDir()
	iconPath := filepath.Join(base, "icons", "distrobox", "ubuntu-distrobox.png")
	require.NoError(t, os.MkdirAll(filepath.Dir(iconPath), 0o750))
	require.NoError(t, os.WriteFile(iconPath, []byte("png"), 0o644))

	err := desktopentry.Generate(context.Background(), desktopentry.Options{
		ContainerName:       "dev",
		ContainerImage:      "docker.io/library/ubuntu:22.04",
		Icon:                "auto",
		DesktopEntryBaseDir: base,
		ExecutablePath:      "/usr/bin/distrobox",
	})
	require.NoError(t, err)

	content, err := os.ReadFile(desktopentry.EntryPath(base, "dev"))
	require.NoError(t, err)
	assert.Contains(t, string(content), "Icon="+iconPath+"\n")
}

func TestDelete_RemovesEntryAndIgnoresMissing(t *testing.T) {
	base := t.TempDir()
	entry := desktopentry.EntryPath(base, "mybox")
	require.NoError(t, os.MkdirAll(filepath.Dir(entry), 0o750))
	require.NoError(t, os.WriteFile(entry, []byte("entry"), 0o644))

	require.NoError(t, desktopentry.Delete(context.Background(), "mybox", base))
	assert.NoFileExists(t, entry)

	// Deleting again is a no-op.
	require.NoError(t, desktopentry.Delete(context.Background(), "mybox", base))
}

func TestDelete_DefaultsToXDGDataHome(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)

	entry := desktopentry.EntryPath(base, "mybox")
	require.NoError(t, os.MkdirAll(filepath.Dir(entry), 0o750))
	require.NoError(t, os.WriteFile(entry, []byte("entry"), 0o644))

	require.NoError(t, desktopentry.Delete(context.Background(), "mybox", ""))
	assert.NoFileExists(t, entry)
}
