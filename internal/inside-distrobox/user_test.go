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

// runInitAddUserBlock runs the "add user" block of distrobox-init through dash
// and returns the passwd and shadow files it leaves behind. NSS (getent)
// resolves the user, as it does for systemd-homed users, but `podman exec
// --user` only reads /etc/passwd, so the user still has to be written there.
func runInitAddUserBlock(t *testing.T, userName, initialShadow string) (string, string) {
	t.Helper()

	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)
	block := extractInitBlock(t, string(initScript), `if ! grep -q "^$(printf '%s' "${container_user_name}"`)

	tmpDir := t.TempDir()
	fakeBin := filepath.Join(tmpDir, "bin")
	passwd := filepath.Join(tmpDir, "passwd")
	shadow := filepath.Join(tmpDir, "shadow")
	require.NoError(t, os.MkdirAll(fakeBin, 0755))
	require.NoError(t, os.WriteFile(passwd, []byte("root:x:0:0::/root:/bin/sh\n"), 0644))
	require.NoError(t, os.WriteFile(shadow, []byte(initialShadow), 0644))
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
		"container_user_name='" + userName + "'\n" +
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

	gotPasswd, err := os.ReadFile(passwd)
	require.NoError(t, err)
	gotShadow, err := os.ReadFile(shadow)
	require.NoError(t, err)
	return string(gotPasswd), string(gotShadow)
}

func TestInitAddsUserMissingFromPasswdFile(t *testing.T) {
	// "jaya" only starts like "jay", so its entry must not be taken for jay's.
	const otherEntries = "root:!:1::::::\njaya:!:1::::::\n"

	cases := []struct {
		name       string
		userName   string
		shadow     string
		wantShadow string
	}{
		{
			name:       "missing shadow entry is added and newline terminated",
			userName:   "jay",
			shadow:     otherEntries,
			wantShadow: otherEntries + "jay::1::::::\n",
		},
		{
			name:       "existing shadow entry is not duplicated",
			userName:   "jay",
			shadow:     otherEntries + "jay::::::::\n",
			wantShadow: otherEntries + "jay::::::::\n",
		},
		{
			name:       "existing shadow entry of a domain user is not duplicated",
			userName:   `DOMAIN\jay`,
			shadow:     otherEntries + `DOMAIN\jay::::::::` + "\n",
			wantShadow: otherEntries + `DOMAIN\jay::::::::` + "\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			passwd, shadow := runInitAddUserBlock(t, tc.userName, tc.shadow)
			assert.Contains(t, passwd, "\n"+tc.userName+":x:60100:60100:"+tc.userName+":/home/jay:/bin/sh\n")
			assert.Equal(t, tc.wantShadow, shadow)
		})
	}
}
