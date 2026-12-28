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

package commands

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var gtkPortalLayout = regexp.MustCompile(`^\(<{1,2}'([a-z,]*:[a-z,]*)'>{1,2},\)$`)

func syncGTKButtonLayout(ctx context.Context, containerHome string) error {
	if os.Geteuid() == 0 || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") {
		return nil
	}

	home, err := filepath.Abs(containerHome)
	if err != nil {
		return fmt.Errorf("resolve absolute path to the container home: %w", err)
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return fmt.Errorf("resolve symlinks in the container home: %w", err)
	}
	configHome, ok := freshGTKConfigHome(home)
	if !ok {
		return nil
	}

	readCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	reply, err := exec.CommandContext(readCtx, "gdbus", "call", "--session", "--timeout", "1",
		"--dest", "org.freedesktop.portal.Desktop", "--object-path", "/org/freedesktop/portal/desktop",
		"--method", "org.freedesktop.portal.Settings.Read", "org.gnome.desktop.wm.preferences",
		"button-layout").Output()
	if err != nil {
		return nil
	}
	layout := gtkGSettingsLayout(string(reply))
	if layout == "" {
		return nil
	}

	if _, ok := freshGTKConfigHome(home); !ok {
		return nil
	}
	writeCtx, cancelWrite := context.WithTimeout(ctx, 2*time.Second)
	defer cancelWrite()
	cmd := exec.CommandContext(writeCtx, "dbus-run-session", "--", "gsettings", "set",
		"org.gnome.desktop.wm.preferences", "button-layout", layout)
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, "DCONF_PROFILE=")
	})
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_CONFIG_HOME="+configHome, "GSETTINGS_BACKEND=dconf")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
	}
	return nil
}

func freshGTKConfigHome(containerHome string) (string, bool) {
	hostHome, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	hostHomeInfo, err := os.Stat(hostHome)
	if err != nil {
		return "", false
	}
	containerHomeInfo, err := os.Stat(containerHome)
	if err != nil || !containerHomeInfo.IsDir() || os.SameFile(hostHomeInfo, containerHomeInfo) {
		return "", false
	}

	hostConfig, err := os.UserConfigDir()
	if err != nil {
		return "", false
	}
	if resolved, err := filepath.EvalSymlinks(filepath.Dir(hostConfig)); err == nil {
		hostConfig = filepath.Join(resolved, filepath.Base(hostConfig))
	}
	configHome := filepath.Join(containerHome, ".config")
	if filepath.Clean(hostConfig) == configHome {
		return "", false
	}
	if configInfo, err := os.Lstat(configHome); err == nil {
		if !configInfo.IsDir() {
			return "", false
		}
		if hostConfigInfo, err := os.Stat(hostConfig); err == nil && os.SameFile(configInfo, hostConfigInfo) {
			return "", false
		}
	} else if !os.IsNotExist(err) {
		return "", false
	}

	_, err = os.Lstat(filepath.Join(configHome, "dconf"))
	return configHome, os.IsNotExist(err)
}

func gtkGSettingsLayout(reply string) string {
	match := gtkPortalLayout.FindStringSubmatch(strings.TrimSpace(reply))
	if match == nil {
		return ""
	}

	sides := strings.Split(match[1], ":")
	for i, side := range sides {
		if side == "" {
			continue
		}
		buttons := strings.Split(side, ",")
		for j, button := range buttons {
			switch button {
			case "icon":
				buttons[j] = "menu"
			case "menu":
				buttons[j] = "appmenu"
			case "appmenu", "minimize", "maximize", "close", "spacer":
			default:
				return ""
			}
		}
		sides[i] = strings.Join(buttons, ",")
	}
	return strings.Join(sides, ":")
}
