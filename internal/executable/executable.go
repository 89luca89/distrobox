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

// Path returns the running executable as it was invoked, by path or from PATH,
// without resolving symlinks. This keeps stable Homebrew and Nix symlinks in
// container mounts and desktop entries, even when invoked via a v1 alias such as
// distrobox-enter. If that is not the same file, Path returns os.Executable's
// result.
func Path() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("failed to get executable path: %w", err)
	}

	// Without a directory in argv0, this is a plain name and LookPath searches PATH.
	candidate, err := exec.LookPath(filepath.Join(filepath.Dir(os.Args[0]), filepath.Base(exe)))
	if err == nil && filepath.IsAbs(candidate) && sameFile(candidate, exe) {
		return candidate, nil
	}

	return exe, nil
}

func sameFile(a, b string) bool {
	resolvedA, errA := filepath.EvalSymlinks(a)
	resolvedB, errB := filepath.EvalSymlinks(b)

	return errA == nil && errB == nil && resolvedA == resolvedB
}
