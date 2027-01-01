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

package desktopentry

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// FallbackIconName is a freedesktop theme icon installed by distrobox
// (icons/hicolor/**/terminal-distrobox-icon). Used when no distro is detected
// or its logo cannot be downloaded.
const FallbackIconName = "terminal-distrobox-icon"

const iconDownloadTimeout = 10 * time.Second

// distroIconBaseURL is the upstream raw asset root for the bundled distro
// logos shipped with the distrobox project.
const distroIconBaseURL = "https://raw.githubusercontent.com/89luca89/distrobox/main/docs/assets/png/distros/"

// distroIconEntry maps a substring expected to appear in a container image
// or container name to the matching desktop icon URL.
type distroIconEntry struct {
	key string
	url string
}

// distroIconMap is ordered from most specific to most generic so that, when
// scanning a hint string for the first matching key, more specific variants
// (e.g. opensuse-tumbleweed, kdeneon) win over short, ambiguous prefixes.
//
// It mirrors the DISTRO_ICON_MAP from the upstream distrobox-generate-entry
// shell script. Keep entries in sync when new distro icons are added under
// docs/assets/png/distros.
//
//nolint:gochecknoglobals // static lookup table, behaves like a constant
var distroIconMap = []distroIconEntry{
	{"opensuse-tumbleweed", distroIconBaseURL + "opensuse-distrobox.png"},
	{"opensuse-leap", distroIconBaseURL + "opensuse-distrobox.png"},
	{"opensuse", distroIconBaseURL + "opensuse-distrobox.png"},
	{"tumbleweed", distroIconBaseURL + "opensuse-distrobox.png"},
	{"kdeneon", distroIconBaseURL + "kdeneon-distrobox.png"},
	{"archlinux", distroIconBaseURL + "arch-distrobox.png"},
	{"alpinelinux", distroIconBaseURL + "alpine-distrobox.png"},
	{"azurelinux", distroIconBaseURL + "azurelinux-distrobox.png"},
	{"kalilinux", distroIconBaseURL + "kali-distrobox.png"},
	{"clear", distroIconBaseURL + "clear-distrobox.png"},
	{"alma", distroIconBaseURL + "alma-distrobox.png"},
	{"alpine", distroIconBaseURL + "alpine-distrobox.png"},
	{"alt", distroIconBaseURL + "alt-distrobox.png"},
	{"arch", distroIconBaseURL + "arch-distrobox.png"},
	{"centos", distroIconBaseURL + "centos-distrobox.png"},
	{"debian", distroIconBaseURL + "debian-distrobox.png"},
	{"deepin", distroIconBaseURL + "deepin-distrobox.png"},
	{"fedora", distroIconBaseURL + "fedora-distrobox.png"},
	{"gentoo", distroIconBaseURL + "gentoo-distrobox.png"},
	{"kali", distroIconBaseURL + "kali-distrobox.png"},
	{"rhel", distroIconBaseURL + "redhat-distrobox.png"},
	{"redhat", distroIconBaseURL + "redhat-distrobox.png"},
	{"rocky", distroIconBaseURL + "rocky-distrobox.png"},
	{"ubuntu", distroIconBaseURL + "ubuntu-distrobox.png"},
	{"vanilla", distroIconBaseURL + "vanilla-distrobox.png"},
	{"void", distroIconBaseURL + "void-distrobox.png"},
}

// lookupDistroIcon returns the icon URL for the first distro key found as a
// substring of hint (case-insensitive). When no key matches it returns the
// empty string so callers can apply their own fallback.
func lookupDistroIcon(hint string) string {
	if hint == "" {
		return ""
	}
	lower := strings.ToLower(hint)
	for _, entry := range distroIconMap {
		if strings.Contains(lower, entry.key) {
			return entry.url
		}
	}
	return ""
}

// ResolveIcon resolves the Icon= value written to a desktop entry.
//
// An explicit icon (anything other than ""/"auto") is returned unchanged. For
// "auto", the distro is detected from distroHint and its bundled logo is cached
// under <iconsDir>/distrobox and downloaded only once: a non-empty cache file
// is reused, a miss is fetched, and a fetch failure falls back to the generic
// terminal theme icon without clobbering any existing cache file.
//
// fetch may be nil, in which case DownloadIcon is used.
func ResolveIcon(
	ctx context.Context,
	icon, distroHint, iconsDir string,
	fetch func(context.Context, string, string) error,
) string {
	if icon != "" && icon != "auto" {
		return icon
	}

	url := lookupDistroIcon(distroHint)
	if url == "" {
		return FallbackIconName
	}

	localPath := filepath.Join(iconsDir, "distrobox", path.Base(url))

	// Cache hit: reuse a previously downloaded icon, so we neither re-download
	// nor risk truncating it (works offline once cached).
	if info, err := os.Stat(localPath); err == nil && info.Size() > 0 {
		return localPath
	}

	if fetch == nil {
		fetch = DownloadIcon
	}
	if err := fetch(ctx, url, localPath); err != nil {
		return FallbackIconName
	}
	return localPath
}

// DownloadIcon downloads url into destPath, creating the parent directory.
// It writes to a temp file and renames atomically, so a partial or failed
// download never leaves a truncated icon in place.
func DownloadIcon(ctx context.Context, url, destPath string) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0o750); err != nil {
		return fmt.Errorf("failed to create icon directory: %w", err)
	}

	ctx, cancel := context.WithTimeout(ctx, iconDownloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("failed to build icon request: %w", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("failed to download icon: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to download icon: status %d", resp.StatusCode)
	}

	tmp, err := os.CreateTemp(filepath.Dir(destPath), ".icon-*")
	if err != nil {
		return fmt.Errorf("failed to create temp icon file: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op once renamed

	if _, err := io.Copy(tmp, resp.Body); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write icon: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close icon file: %w", err)
	}

	if err := os.Rename(tmpName, destPath); err != nil {
		return fmt.Errorf("failed to finalize icon: %w", err)
	}
	return nil
}
