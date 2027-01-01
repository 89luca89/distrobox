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

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/89luca89/distrobox/pkg/config"
)

func TestDefaultConfigValues(t *testing.T) {
	cfg := config.DefaultValues()

	assert.Equal(t, "autodetect", cfg.ContainerManagerType)
	assert.Equal(t, "sudo", cfg.SudoProgram)
	assert.False(t, cfg.Verbose)
	assert.Equal(t, "registry.fedoraproject.org/fedora-toolbox:latest", cfg.DefaultContainerImage)
	assert.Equal(t, "my-distrobox", cfg.DefaultContainerName)
}

func TestLegacyContainerDefaults(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	dir := config.UserConfigDir()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	base := "container_name=base\ncontainer_image=base-image\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "distrobox.conf"), []byte(base), 0o600))

	rc := filepath.Join(home, ".distroboxrc")
	legacy := "container_name_default=dev\ncontainer_image_default=dev-image\n"
	require.NoError(t, os.WriteFile(rc, []byte(legacy), 0o600))
	cfg, err := config.LoadValues()
	require.NoError(t, err)
	assert.Equal(t, "dev", cfg.DefaultContainerName)
	assert.Equal(t, "dev-image", cfg.DefaultContainerImage)

	// A canonical key wins over its alias in the same file, regardless of order.
	mixed := "container_name=custom\n" + legacy + "container_image=custom-image\n"
	require.NoError(t, os.WriteFile(rc, []byte(mixed), 0o600))
	cfg, err = config.LoadValues()
	require.NoError(t, err)
	assert.Equal(t, "custom", cfg.DefaultContainerName)
	assert.Equal(t, "custom-image", cfg.DefaultContainerImage)
}
