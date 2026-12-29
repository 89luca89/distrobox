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
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/ini.v1"
)

type syntaxTest struct {
	name     string
	manifest string
	values   []string // Values of init_hooks in [box]
}

func syntaxTests() []syntaxTest {
	return []syntaxTest{
		{"plain value", "[box]\ninit_hooks=echo a", []string{"echo a"}},
		{"empty value", "[box]\ninit_hooks=\ninit_hooks=\"\"", []string{"", ""}},
		{"spaces", " [box] \n\n\t init_hooks \t=  echo a  \n", []string{"echo a"}},
		{"colon delimiter", "[box]\ninit_hooks : echo a=b", []string{"echo a=b"}},
		{"quoted name", "[box]\n\"init_hooks\"=a\n`init_hooks`=b\n\"\"\"init_hooks\"\"\"=c", []string{"a", "b", "c"}},
		{"comments", "# [a]\n[box] ; b\n;init_hooks=c\ninit_hooks=d # e\ninit_hooks=f;g", []string{"d", "f"}},
		{"only a comment", "[box]\ninit_hooks= # comment", []string{""}},
		{"double quotes", `[box]
init_hooks="echo 'a' # b" # comment`, []string{"echo 'a' # b"}},
		{"single quotes", `[box]
init_hooks='echo "a" # b' # comment`, []string{`echo "a" # b`}},
		{"escaped quotes", `[box]
init_hooks="echo \"a # b\"" ; comment`, []string{`"echo \"a # b\""`}},
		{"quotes inside a value", `[box]
init_hooks=echo "a" 'b'`, []string{`echo "a" 'b'`}},
		{"unclosed quote", `[box]
init_hooks="echo a # b`, []string{`"echo a # b`}},
		{"variables", "[box]\nhome=/a\ninit_hooks=echo %(home)s $HOME", []string{"echo %(home)s $HOME"}},
		{"backquotes", "[box]\ninit_hooks=`echo # a\n  b` # comment", []string{"echo # a\n  b"}},
		{"triple quotes on one line", `[box]
init_hooks="""echo "a" # b""" # comment`, []string{`echo "a" # b`}},
		{"triple quotes on several lines", "[box]\ninit_hooks=\"\"\"a\n[b]\ninit_hooks=c\n\"\"\"", []string{"a\n[b]\ninit_hooks=c\n"}},
		{"triple quotes before a backslash", "[box]\ninit_hooks=\"\"\"a\nb\"\"\" \\\nc\"\"\"", []string{"a\nb\"\"\" \\\nc"}},
		{"continuation lines", "[box]\ninit_hooks=a \\\n  b \\\n  c # d\ninit_hooks=e", []string{"a b c # d", "e"}},
		{"continuation ended by an empty line", "[box]\ninit_hooks=a\\\n\ninit_hooks=b", []string{"a", "b"}},
		{"continuation at the end", "[box]\ninit_hooks=a\\", []string{"a"}},
		{"repeated values", "[box]\ninit_hooks=a\ninit_hooks=b\ninit_hooks=a", []string{"a", "b", "a"}},
		{"repeated section", "[box]\ninit_hooks=a\n[b]\ninit_hooks=b\n[box]\ninit_hooks=c", []string{"a", "c"}},
		{"child section", "[a]\ninit_hooks=a\n[a.b]\n[box]\ninit_hooks=b", []string{"b"}},
		{"byte order mark", "\ufeff[box]\ninit_hooks=a", []string{"a"}},
		{"windows line endings", "[box]\r\n\r\ninit_hooks=\"a\" # b\r\ninit_hooks=c \\\r\n  d\r\n", []string{"a", "c d"}},
	}
}

func TestReadSections_Syntax(t *testing.T) {
	for _, tt := range syntaxTests() {
		t.Run(tt.name, func(t *testing.T) {
			sections, err := readSections(tt.manifest)
			require.NoError(t, err)

			box := findSection(sections, "box")
			require.NotNil(t, box)

			var values []string
			for _, opt := range box.options {
				if opt.name == "init_hooks" {
					values = append(values, opt.value)
				}
			}
			assert.Equal(t, tt.values, values)

			assertMatchesGoINI(t, tt.manifest)
		})
	}
}

func TestReadSections_KeepsDeclarationOrder(t *testing.T) {
	sections, err := readSections("[a]\nhome=1\ninclude=b\nhome=2\n[b]\nroot=true\n[a]\ninclude=c\nhome=1\n")
	require.NoError(t, err)

	assert.Equal(t, []*manifestSection{
		{name: "a", options: []option{{"home", "1"}, {"include", "b"}, {"home", "2"}, {"include", "c"}, {"home", "1"}}},
		{name: "b", options: []option{{"root", "true"}}},
	}, sections)
}

func invalidManifests() map[string]string {
	return map[string]string{
		"[box":                        "unclosed section: [box",
		"[]":                          "empty section name",
		"[box]\nimage":                "key-value delimiter not found: image",
		"[box]\n=ubuntu":              "empty key name: =ubuntu",
		"[box]\n\"\" image=ubuntu":    "empty key name",
		"[box]\n\"image=ubuntu":       "missing closing key quote",
		"[box]\nimage=\"\"\"ubuntu\n": "missing closing quote",
		"[box]\nimage=`ubuntu\n":      "missing closing quote",
		"image=ubuntu":                "key-value pair found outside of a section",
		"[box]\n[DEFAULT]\nroot=true": "key-value pair found outside of a section",
	}
}

func TestReadSections_Invalid(t *testing.T) {
	for manifest, expected := range invalidManifests() {
		t.Run(manifest, func(t *testing.T) {
			_, err := readSections(manifest)
			require.ErrorContains(t, err, expected)

			assertMatchesGoINI(t, manifest)
		})
	}
}

func TestReadSections_ExampleManifest(t *testing.T) {
	assertMatchesGoINI(t, readExampleManifest(t))
}

// The reader differs from go-ini on purpose in these cases, see differsFromGoINI.
func TestReadSections_DifferencesFromGoINI(t *testing.T) {
	t.Run("numbered keys", func(t *testing.T) {
		const data = "[a]\n-=x\n[a]\n-=y\n"
		_, err := readWithGoINI(data)
		require.Error(t, err)

		// "-" is an unknown option, and those are ignored.
		sections, err := readSections(data)
		require.NoError(t, err)
		assert.Equal(t, []option{{"-", "x"}, {"-", "y"}}, sections[0].options)
	})

	t.Run("triple quotes opened at the end", func(t *testing.T) {
		const data = "[a]\nhome=\"\"\""
		sections, err := readWithGoINI(data)
		require.NoError(t, err)
		assert.Equal(t, []string{`"""`}, sections[0].values["home"])

		_, err = readSections(data)
		require.ErrorContains(t, err, "missing closing quote")
	})

	t.Run("UTF-16 byte order mark", func(t *testing.T) {
		// go-ini skips the mark, but does not decode the text after it.
		const data = "\xff\xfe[a]\n"
		_, err := readWithGoINI(data)
		require.NoError(t, err)

		_, err = readSections(data)
		require.Error(t, err)
	})
}

func FuzzReadSections(f *testing.F) {
	for _, tt := range syntaxTests() {
		f.Add(tt.manifest)
	}
	for manifest := range invalidManifests() {
		f.Add(manifest)
	}
	f.Add("[a]\n-=x\n[a]\n-=y\n")
	f.Add("[a]\nhome=\"\"\"")
	f.Add("\xff\xfe[a]\n")
	f.Add(readExampleManifest(f))

	f.Fuzz(assertMatchesGoINI)
}

func readExampleManifest(tb testing.TB) string {
	tb.Helper()

	data, err := os.ReadFile("../../extras/distrobox-example-manifest.ini")
	require.NoError(tb, err)
	return string(data)
}

// groupedSection holds the values of each option, as go-ini groups them.
type groupedSection struct {
	name   string
	values map[string][]string
}

// assertMatchesGoINI checks that the reader and go-ini accept the same manifests, with the same values.
func assertMatchesGoINI(t *testing.T, data string) {
	t.Helper()

	sections, err := readSections(data)
	if differsFromGoINI(data, sections, err) {
		return
	}

	expected, iniErr := readWithGoINI(data)
	if iniErr != nil {
		require.Error(t, err, "go-ini: %v", iniErr)
		return
	}
	require.NoError(t, err)

	var actual []groupedSection
	for _, section := range sections {
		values := make(map[string][]string)
		for _, opt := range section.options {
			values[opt.name] = append(values[opt.name], opt.value)
		}
		actual = append(actual, groupedSection{section.name, values})
	}
	assert.Equal(t, expected, actual)
}

// differsFromGoINI reports whether a manifest is one of the cases in TestReadSections_DifferencesFromGoINI.
func differsFromGoINI(data string, sections []*manifestSection, err error) bool {
	if err != nil {
		opened := strings.HasSuffix(data, `"""`) && strings.Contains(err.Error(), "missing closing quote")
		data = strings.TrimLeft(data, "\ufeff")
		return opened || strings.HasPrefix(data, "\xff\xfe") || strings.HasPrefix(data, "\xfe\xff")
	}

	return slices.ContainsFunc(sections, func(s *manifestSection) bool {
		return slices.ContainsFunc(s.options, func(opt option) bool { return opt.name == "-" })
	})
}

func readWithGoINI(data string) ([]groupedSection, error) {
	cfg, err := ini.LoadSources(ini.LoadOptions{
		AllowShadows:               true,
		AllowDuplicateShadowValues: true,
		PreserveEmptyShadowValues:  true,
	}, []byte(data))
	if err != nil {
		return nil, err
	}

	var sections []groupedSection
	for _, section := range cfg.Sections() {
		if section.Name() == ini.DefaultSection {
			if len(section.Keys()) > 0 {
				return nil, errors.New("key-value pair found outside of a section")
			}
			continue
		}

		values := make(map[string][]string)
		for _, key := range section.Keys() {
			values[key.Name()] = key.ValueWithShadows()
		}
		sections = append(sections, groupedSection{section.Name(), values})
	}
	return sections, nil
}
