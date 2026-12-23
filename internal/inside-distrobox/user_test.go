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

// TestInitAddsUserMissingFromPasswdFile runs the "add user" block of
// distrobox-init through dash. NSS (getent) resolves the user, as it does for
// systemd-homed users, but `podman exec --user` only reads /etc/passwd, so the
// user still has to be written there.
func TestInitAddsUserMissingFromPasswdFile(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	// Extract the block: from its "if" line up to the first top-level "fi".
	const startMarker = `if ! grep -q "^$(printf '%s' "${container_user_name}"`
	start := strings.Index(string(initScript), startMarker)
	require.NotEqual(t, -1, start, "add user block not found in distrobox-init")
	endRel := strings.Index(string(initScript)[start:], "\nfi\n")
	require.NotEqual(t, -1, endRel, "end of add user block not found in distrobox-init")
	block := string(initScript)[start : start+endRel+len("\nfi\n")]

	tmpDir := t.TempDir()
	fakeBin := filepath.Join(tmpDir, "bin")
	passwd := filepath.Join(tmpDir, "passwd")
	require.NoError(t, os.MkdirAll(fakeBin, 0755))
	require.NoError(t, os.WriteFile(passwd, []byte("root:x:0:0::/root:/bin/sh\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "group"), nil, 0644))

	// getent resolves the user from a source other than the passwd file, and
	// useradd refuses to add it for that same reason.
	getent := "#!/bin/sh\necho 'jay:x:60100:60100::/home/jay:/bin/sh'\n"
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "getent"), []byte(getent), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "useradd"), []byte("#!/bin/sh\nexit 9\n"), 0755))
	// Keep the existing-user branch away from the real user database.
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "id"), []byte("#!/bin/sh\n"), 0755))
	require.NoError(t, os.WriteFile(filepath.Join(fakeBin, "usermod"), []byte("#!/bin/sh\n"), 0755))

	// Point the block at the fake passwd, group and shadow files.
	block = strings.ReplaceAll(block, "/etc/", tmpDir+"/")

	script := "set -o errexit\n" +
		"container_user_name=jay\n" +
		"container_user_uid=60100\n" +
		"container_user_gid=60100\n" +
		"container_user_home=/home/jay\n" +
		"additional_groups=\n" +
		"SHELL=/bin/sh\n" +
		block

	cmd := exec.Command(dashPath, "-c", script)
	cmd.Env = append(os.Environ(), "PATH="+fakeBin+string(os.PathListSeparator)+os.Getenv("PATH"))
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "add user block failed: %s", out)

	got, err := os.ReadFile(passwd)
	require.NoError(t, err)
	assert.Contains(t, string(got), "\njay:x:60100:60100:jay:/home/jay:/bin/sh\n")
}
