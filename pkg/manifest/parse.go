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

package manifest

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/89luca89/distrobox/internal/userenv"
)

// volumesOption is the name used for both `volume` and `volumes`.
const volumesOption = "volumes"

// Item represents a single section in the manifest file.
type Item struct {
	Name               string
	AdditionalFlags    []string
	AdditionalPackages []string
	Entry              bool
	Home               string
	Hostname           string
	Image              string
	Clone              string
	Init               bool
	Nvidia             bool
	InitHooks          []string
	PreInitHooks       []string
	AlwaysPull         bool
	Root               bool
	StartNow           bool
	UnshareGroups      bool
	UnshareIPC         bool
	UnshareNetns       bool
	UnshareProcess     bool
	UnshareDevsys      bool
	UnshareAll         bool
	Volumes            []string
	ExportedApps       []string
	ExportedBins       []string
	ExportedBinsPath   string
}

// manifestSection is a section of the manifest file.
type manifestSection struct {
	name    string
	options []option       // As declared, including the include directives
	values  []optionValues // Set once the includes are resolved
}

// optionValues holds the values set for an option.
type optionValues struct {
	name   string
	values []string // Without repeated values for list options, only the last one for the others
}

// Parse reads and parses a manifest file from the given filepath or URL.
// It supports 'include=' directives to include sections within the same file.
// Returns a slice of Item structs representing each section in the manifest.
func Parse(ctx context.Context, filepath string) ([]Item, error) {
	data, err := readData(ctx, filepath)
	if err != nil {
		return nil, fmt.Errorf("failed to read manifest: %w", err)
	}

	sections, err := readSections(string(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse INI: %w", err)
	}

	if err := expandIncludes(sections); err != nil {
		return nil, fmt.Errorf("failed to expand includes: %w", err)
	}

	env := userenv.LoadUserEnvironment(ctx)

	items := make([]Item, 0, len(sections))
	for _, section := range sections {
		items = append(items, sectionToItem(section, env))
	}

	return items, nil
}

// expandIncludes resolves include= directives by adding the values of the referenced sections in their place.
func expandIncludes(sections []*manifestSection) error {
	processing := make(map[string]bool) // Currently in call stack (cycle detection)
	processed := make(map[string]bool)  // Already fully resolved (skip duplicates)

	for _, section := range sections {
		if err := resolveIncludes(sections, section, processing, processed); err != nil {
			return err
		}
	}

	return nil
}

func resolveIncludes(sections []*manifestSection, section *manifestSection, processing, processed map[string]bool) error {
	name := section.name

	if processed[name] {
		return nil
	}
	if processing[name] {
		return fmt.Errorf("circular include detected: %s", name)
	}

	processing[name] = true

	for _, opt := range section.options {
		if opt.value == "" {
			continue // An empty value, such as home="", means not set.
		}
		if opt.name != "include" {
			section.addValue(opt.name, opt.value)
			continue
		}

		src := findSection(sections, opt.value)
		if src == nil {
			return fmt.Errorf("included section [%s] not found", opt.value)
		}

		if err := resolveIncludes(sections, src, processing, processed); err != nil {
			return err
		}

		section.addValuesFrom(src)
	}

	processed[name] = true
	return nil
}

// isListOption reports whether an option accumulates its values instead of keeping only the last one.
func isListOption(name string) bool {
	switch name {
	case "additional_flags", "additional_packages", "exported_apps", "exported_bins", "init_hooks", "pre_init_hooks", volumesOption:
		return true
	default:
		return false
	}
}

// addValue adds value to a list option if it is new, or replaces the value of a single-value option.
func (s *manifestSection) addValue(name, value string) {
	if name == "volume" {
		// `volume` is the reference shell key (distrobox-assemble:63,451);
		// `volumes` is also accepted.
		name = volumesOption
	}

	i := slices.IndexFunc(s.values, func(v optionValues) bool { return v.name == name })
	if i == -1 {
		i = len(s.values)
		s.values = append(s.values, optionValues{name: name})
	}

	if !isListOption(name) {
		s.values[i].values = []string{value}
	} else if !slices.Contains(s.values[i].values, value) {
		s.values[i].values = append(s.values[i].values, value)
	}
}

// addValuesFrom adds the values of an included section.
func (s *manifestSection) addValuesFrom(src *manifestSection) {
	for _, opt := range src.values {
		for _, value := range opt.values {
			s.addValue(opt.name, value)
		}
	}
}

// sectionToItem converts a manifestSection to an Item struct.
func sectionToItem(section *manifestSection, env *userenv.UserEnvironment) Item { //nolint:funlen // Function length is acceptable here.
	item := Item{Name: strings.TrimSpace(section.name)}

	// default, to be overridden by manifest value if provided
	item.ExportedBinsPath = env.Home + "/.local/bin"

	for _, opt := range section.values {
		vals := opt.values
		last := vals[len(vals)-1]

		switch opt.name {
		case "image":
			item.Image = last
		case "clone":
			item.Clone = last
		case "home":
			item.Home = last
		case "hostname":
			item.Hostname = last
		case "exported_bins_path":
			item.ExportedBinsPath = expandHome(last, env.Home)

		case "init":
			item.Init = parseBool(last)
		case "nvidia":
			item.Nvidia = parseBool(last)
		case "entry":
			item.Entry = parseBool(last)
		case "pull":
			item.AlwaysPull = parseBool(last)
		case "root":
			item.Root = parseBool(last)
		case "start_now":
			item.StartNow = parseBool(last)
		case "unshare_groups":
			item.UnshareGroups = parseBool(last)
		case "unshare_ipc":
			item.UnshareIPC = parseBool(last)
		case "unshare_netns":
			item.UnshareNetns = parseBool(last)
		case "unshare_process":
			item.UnshareProcess = parseBool(last)
		case "unshare_devsys":
			item.UnshareDevsys = parseBool(last)
		case "unshare_all":
			item.UnshareAll = parseBool(last)

		case "additional_flags":
			for _, v := range vals {
				item.AdditionalFlags = append(item.AdditionalFlags, strings.Fields(v)...)
			}
		case "additional_packages":
			for _, v := range vals {
				item.AdditionalPackages = append(item.AdditionalPackages, strings.Fields(v)...)
			}
		case "exported_apps":
			for _, v := range vals {
				item.ExportedApps = append(item.ExportedApps, strings.Fields(v)...)
			}
		case "exported_bins":
			for _, v := range vals {
				item.ExportedBins = append(item.ExportedBins, strings.Fields(v)...)
			}

		case "init_hooks":
			item.InitHooks = append(item.InitHooks, vals...)
		case "pre_init_hooks":
			item.PreInitHooks = append(item.PreInitHooks, vals...)
		case volumesOption:
			// Values are whitespace-split so a single `volume="/a:/b /c:/d"`
			// yields separate mounts, matching the shell.
			for _, v := range vals {
				item.Volumes = append(item.Volumes, strings.Fields(v)...)
			}
		}
	}

	return item
}

// parseBool parses a string as a boolean (true/1).
func parseBool(s string) bool {
	return s == "true" || s == "1"
}

// expandHome replaces a leading ~ or ~/ with home, as the shell did for the
// documented exported_bins_path="~/.local/bin". ~user is left as written.
func expandHome(path, home string) string {
	if path == "~" {
		return home
	}
	if rest, ok := strings.CutPrefix(path, "~/"); ok {
		return home + "/" + rest
	}
	return path
}

// readData reads data from a local file or a URL.
func readData(ctx context.Context, path string) ([]byte, error) {
	if u, err := url.Parse(path); err == nil && u.Scheme != "" && u.Host != "" {
		return fetchURL(ctx, path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return data, nil
}

// fetchURL retrieves data from the specified URL.
func fetchURL(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create HTTP request: %w", err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	var buf bytes.Buffer
	_, err = io.Copy(&buf, resp.Body)

	return buf.Bytes(), err
}
