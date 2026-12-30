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

func extractInitBlock(t *testing.T, src, startMarker string) string {
	t.Helper()
	start := strings.Index(src, startMarker)
	require.NotEqual(t, -1, start, "block %q not found in distrobox-init", startMarker)
	endRel := strings.Index(src[start:], "\nfi\n")
	require.NotEqual(t, -1, endRel, "end of block %q not found in distrobox-init", startMarker)
	return src[start : start+endRel+len("\nfi\n")]
}

func runInitGroupBlocks(t *testing.T, shellPath, initial string, startMarkers ...string) string {
	t.Helper()

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	var blocks strings.Builder
	for _, marker := range startMarkers {
		blocks.WriteString(extractInitBlock(t, string(initScript), marker))
	}

	tmpDir := t.TempDir()
	groupFile := filepath.Join(tmpDir, "group")
	fakeBin := filepath.Join(tmpDir, "bin")
	require.NoError(t, os.WriteFile(groupFile, []byte(initial), 0644))
	require.NoError(t, os.MkdirAll(fakeBin, 0755))

	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "groupadd"), []byte("#!/bin/sh\nexit 1\n"), 0755))

	script := "container_user_name=user\n" +
		"container_user_gid=1000\n" +
		strings.ReplaceAll(blocks.String(), "/etc/group", groupFile)
	scriptPath := filepath.Join(tmpDir, "group-block.sh")
	require.NoError(t, os.WriteFile(scriptPath, []byte(script), 0755))

	cmd := exec.Command(shellPath, scriptPath)
	cmd.Env = append(os.Environ(), "PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))

	group, err := os.ReadFile(groupFile)
	require.NoError(t, err)
	return string(group)
}

func TestInitGroupEntriesNewlineTerminated(t *testing.T) {
	const (
		ttyBlock  = `if ! grep -q tty /etc/group; then`
		userBlock = `if ! grep -q "^${container_user_name}:" /etc/group; then`
	)

	cases := []struct {
		name         string
		startMarkers []string
		want         string
	}{
		{
			name:         "tty group entry is newline terminated",
			startMarkers: []string{ttyBlock},
			want:         "root:x:0:\ntty:x:5:\n",
		},
		{
			name:         "manual user group entry starts on its own line",
			startMarkers: []string{ttyBlock, userBlock},
			want:         "root:x:0:\ntty:x:5:\nuser:x:1000:\n",
		},
	}

	for _, shell := range []string{"dash", "bash"} {
		shellPath, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("skipping %s: not installed", shell)
			continue
		}
		for _, tc := range cases {
			t.Run(shell+"/"+tc.name, func(t *testing.T) {
				got := runInitGroupBlocks(t, shellPath, "root:x:0:\n", tc.startMarkers...)
				assert.Equal(t, tc.want, got)
			})
		}
	}
}
