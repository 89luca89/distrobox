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

package insidedistrobox_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInitTTYGroupIsNewlineTerminated runs the tty and user group blocks of
// distrobox-init through dash against a fake /etc/group and checks that the
// manually appended entries end up on separate lines.
func TestInitTTYGroupIsNewlineTerminated(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	// Extract each block: from its "if" line up to the first top-level "fi".
	var blocks strings.Builder
	for _, startMarker := range []string{
		`if ! grep -q tty /etc/group; then`,
		`if ! grep -q "^${container_user_name}:" /etc/group; then`,
	} {
		start := strings.Index(string(initScript), startMarker)
		require.NotEqual(t, -1, start, "block %q not found in distrobox-init", startMarker)
		endRel := strings.Index(string(initScript)[start:], "\nfi\n")
		require.NotEqual(t, -1, endRel, "end of block %q not found in distrobox-init", startMarker)
		blocks.WriteString(string(initScript)[start : start+endRel+len("\nfi\n")])
	}

	tmpDir := t.TempDir()
	groupFile := filepath.Join(tmpDir, "group")
	fakeBin := filepath.Join(tmpDir, "bin")
	require.NoError(t, os.WriteFile(groupFile, []byte("root:x:0:\n"), 0644))
	require.NoError(t, os.MkdirAll(fakeBin, 0755))

	// Fake groupadd always fails, to exercise the manual group creation.
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "groupadd"), []byte("#!/bin/sh\nexit 1\n"), 0755))

	script := "container_user_name=user\n" +
		"container_user_gid=1000\n" +
		strings.ReplaceAll(blocks.String(), "/etc/group", groupFile)
	scriptPath := filepath.Join(tmpDir, "group-block.sh")
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0755))

	cmd := exec.Command(dashPath, scriptPath)
	cmd.Env = append(os.Environ(), "PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))

	group, err := os.ReadFile(groupFile)
	require.NoError(t, err)
	assert.Equal(t, "root:x:0:\ntty:x:5:\nuser:x:1000:\n", string(group))
}
