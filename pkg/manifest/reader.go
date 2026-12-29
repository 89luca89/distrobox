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
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// defaultSection is the name the INI format reserves for options outside of any section.
const defaultSection = "DEFAULT"

// option is a single key-value pair of a manifest section.
type option struct {
	name  string
	value string
}

// lineReader returns the lines of a manifest one by one.
type lineReader struct {
	rest string
}

// readSections reads the sections of a manifest, keeping their options in declaration order.
// A section declared more than once is returned once, with the options of all its declarations.
//
// The syntax is the part of the INI format that manifests can already use:
//   - "[name]" starts a section. "name=value" and "name: value" set an option in it.
//   - A line starting with "#" or ";" is a comment. Both also start a comment after a value,
//     but not inside a quoted value or in a value that uses continuation lines.
//   - Names can be enclosed in ", """ or `, and values in ", ', """ or `.
//   - Values in """ or ` are taken literally and can span several lines.
//   - A value ending with a backslash continues on the next line.
//
// Options outside of a section or without a delimiter are errors. Escape sequences, variables such
// as %(name)s, numbered "-" options and inheritance from [a] to [a.b] are not supported.
func readSections(data string) ([]*manifestSection, error) {
	r := &lineReader{rest: strings.TrimLeft(data, "\ufeff")}

	var sections []*manifestSection
	var current *manifestSection

	for line := r.next(); line != ""; line = r.next() {
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}

		if line[0] == '[' {
			name, err := parseSectionName(line)
			if err != nil {
				return nil, err
			}

			current = findSection(sections, name)
			if current == nil && name != defaultSection {
				current = &manifestSection{name: name}
				sections = append(sections, current)
			}
			continue
		}

		opt, err := r.readOption(line)
		if err != nil {
			return nil, err
		}
		if current == nil {
			return nil, errors.New("key-value pair found outside of a section")
		}
		current.options = append(current.options, opt)
	}

	return sections, nil
}

// next returns the next line with its line ending, or an empty string at the end of the manifest.
func (r *lineReader) next() string {
	end := strings.IndexByte(r.rest, '\n') + 1
	if end == 0 {
		end = len(r.rest)
	}

	line := r.rest[:end]
	r.rest = r.rest[end:]
	return line
}

// readOption reads the option that starts at the given line.
func (r *lineReader) readOption(line string) (option, error) {
	name, value, err := splitOption(line)
	if err != nil {
		return option{}, err
	}

	value = strings.TrimLeftFunc(value, unicode.IsSpace)
	for _, quote := range []string{`"""`, "`"} {
		if quoted, ok := strings.CutPrefix(value, quote); ok {
			value, err = r.readQuoted(quoted, quote)
			return option{name: name, value: value}, err
		}
	}

	value = strings.TrimSpace(value)
	if start, ok := strings.CutSuffix(value, `\`); ok {
		return option{name: name, value: r.readContinuation(start)}, nil
	}

	return option{name: name, value: trimQuotes(trimComment(value))}, nil
}

// readQuoted reads a value up to its closing quote, which can be on a later line.
func (r *lineReader) readQuoted(value, quote string) (string, error) {
	if end := strings.LastIndex(value, quote); end != -1 {
		return value[:end], nil
	}

	var sb strings.Builder
	sb.WriteString(value)
	for line := r.next(); line != ""; line = r.next() {
		end := strings.LastIndex(line, quote)
		// A quote followed by a backslash does not close the value.
		if end != -1 && !strings.HasSuffix(strings.TrimSpace(line[end:]), `\`) {
			sb.WriteString(line[:end])
			return sb.String(), nil
		}
		sb.WriteString(line)
	}

	return "", fmt.Errorf("missing closing quote: %s%s", quote, value)
}

// readContinuation appends the following lines to a value, for as long as they end with a backslash.
func (r *lineReader) readContinuation(value string) string {
	var sb strings.Builder
	sb.WriteString(value)
	for {
		line := strings.TrimSpace(r.next())
		start, ok := strings.CutSuffix(line, `\`)
		sb.WriteString(start)
		if !ok {
			return sb.String()
		}
	}
}

// parseSectionName returns the name in a section header.
func parseSectionName(line string) (string, error) {
	end := strings.LastIndexByte(line, ']')
	if end == -1 {
		return "", fmt.Errorf("unclosed section: %s", line)
	}
	if end == 1 {
		return "", errors.New("empty section name")
	}

	return line[1:end], nil
}

// splitOption splits a line into the name of an option, which can be quoted, and its raw value.
func splitOption(line string) (string, string, error) {
	name, rest, quoted := "", line, false

	for _, quote := range []string{`"""`, `"`, "`"} {
		if inner, ok := strings.CutPrefix(line, quote); ok {
			if name, rest, quoted = strings.Cut(inner, quote); !quoted {
				return "", "", fmt.Errorf("missing closing key quote: %s", line)
			}
			break
		}
	}

	delimiter := strings.IndexAny(rest, "=:")
	if delimiter == -1 {
		return "", "", fmt.Errorf("key-value delimiter not found: %s", line)
	}
	if !quoted {
		name = rest[:delimiter]
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", fmt.Errorf("empty key name: %s", line)
	}

	return name, rest[delimiter+1:], nil
}

// trimComment removes an inline comment, ignoring the comment characters inside a leading quoted string.
func trimComment(value string) string {
	var quote byte
	for i := 0; i < len(value); i++ {
		switch c := value[i]; {
		case quote == '"' && c == '\\':
			i++
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case i == 0 && (c == '"' || c == '\''):
			quote = c
		case c == '#' || c == ';':
			return strings.TrimSpace(value[:i])
		}
	}

	return value
}

// trimQuotes removes the quotes around a value, unless the same quote is also used inside it.
func trimQuotes(value string) string {
	for _, quote := range []string{`"`, `'`} {
		if inner, ok := strings.CutPrefix(value, quote); ok && inner != "" && strings.Index(inner, quote) == len(inner)-1 {
			return inner[:len(inner)-1]
		}
	}

	return value
}

// findSection returns the section with the given name, or nil if there is none.
func findSection(sections []*manifestSection, name string) *manifestSection {
	i := slices.IndexFunc(sections, func(s *manifestSection) bool { return s.name == name })
	if i == -1 {
		return nil
	}

	return sections[i]
}
