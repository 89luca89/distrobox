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

// Package executable locates the running distrobox binary.
package executable

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Path returns the path of the distrobox binary as the user reaches it, without
// resolving symlinks.
//
// On Linux os.Executable resolves them. Package managers such as Homebrew and
// Nix link a stable path to a versioned directory, which goes away on upgrade,
// so the resolved path must not end up in container mounts or desktop entries.
func Path() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to get executable path: %w", err)
	}

	return unresolved(os.Args[0], exe), nil
}

// unresolved returns the binary next to argv0 when it is the same file as exe,
// and exe otherwise. It keeps exe's name, as argv0 may be a v1 entry point such
// as distrobox-enter.
func unresolved(argv0, exe string) string {
	invoked, err := exec.LookPath(argv0)
	if err != nil {
		return exe
	}
	invoked, err = filepath.Abs(invoked)
	if err != nil {
		return exe
	}

	candidate := filepath.Join(filepath.Dir(invoked), filepath.Base(exe))
	//nolint:gosec // the path is only compared with exe
	candidateInfo, err := os.Stat(candidate)
	if err != nil {
		return exe
	}
	exeInfo, err := os.Stat(exe)
	if err != nil || !os.SameFile(candidateInfo, exeInfo) {
		return exe
	}

	return candidate
}
