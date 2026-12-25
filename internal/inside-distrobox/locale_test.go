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
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInitLocaleGenEntry runs every sed command of distrobox-init that enables
// the host locale through dash, and checks that the matching entry is
// uncommented without being rewritten.
func TestInitLocaleGenEntry(t *testing.T) {
	dashPath, err := exec.LookPath("dash")
	require.NoError(t, err)

	initScript, err := os.ReadFile("assets/distrobox-init")
	require.NoError(t, err)

	// apt, emerge and pacman edit locale.gen, xbps edits libc-locales.
	sedLine := regexp.MustCompile(`(?m)^\s*(sed -i ".*\$\{HOST_LOCALE\}.*") (/etc/locale\.gen|/etc/default/libc-locales)$`)
	matches := sedLine.FindAllStringSubmatch(string(initScript), -1)
	require.Len(t, matches, 4, "unexpected number of host locale sed commands in distrobox-init")

	tests := []struct {
		name       string
		hostLocale string
		content    string
		expected   string
	}{
		{
			name:       "entry without codeset in its name",
			hostLocale: "en_IN.UTF-8",
			content:    "# en_IL UTF-8\n# en_IN UTF-8\n",
			expected:   "# en_IL UTF-8\nen_IN UTF-8\n",
		},
		{
			name:       "no space after the comment sign",
			hostLocale: "en_IN.UTF-8",
			content:    "#en_IN UTF-8  \n",
			expected:   "en_IN UTF-8  \n",
		},
		{
			name:       "entry with codeset in its name",
			hostLocale: "de_DE.UTF-8",
			content:    "# de_DE ISO-8859-1\n# de_DE.UTF-8 UTF-8\n# de_DE@euro ISO-8859-15\n",
			expected:   "# de_DE ISO-8859-1\nde_DE.UTF-8 UTF-8\n# de_DE@euro ISO-8859-15\n",
		},
		{
			name:       "entry whose name ends like the host locale",
			hostLocale: "zh_TW.UTF-8",
			content:    "# lzh_TW UTF-8\n# zh_TW.UTF-8 UTF-8\n",
			expected:   "# lzh_TW UTF-8\nzh_TW.UTF-8 UTF-8\n",
		},
		{
			name:       "already enabled entry",
			hostLocale: "en_IN.UTF-8",
			content:    "en_IN UTF-8\n",
			expected:   "en_IN UTF-8\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, match := range matches {
				localeFile := filepath.Join(t.TempDir(), "locales")
				require.NoError(t, os.WriteFile(localeFile, []byte(tt.content), 0644))

				cmd := exec.Command(dashPath, "-c", match[1]+` "$1"`, "dash", localeFile)
				cmd.Env = append(os.Environ(), "HOST_LOCALE="+tt.hostLocale)
				output, err := cmd.CombinedOutput()
				require.NoError(t, err, string(output))

				actual, err := os.ReadFile(localeFile)
				require.NoError(t, err)
				assert.Equal(t, tt.expected, string(actual), strings.TrimSpace(match[0]))
			}
		})
	}
}
