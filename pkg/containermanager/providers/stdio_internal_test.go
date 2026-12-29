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

package providers

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestInteractiveRunDiscardStdout checks that DiscardStdout only drops the
// engine's stdout, like `> /dev/null` in distrobox-enter: stdin is still
// inherited, stderr still reaches the terminal, and a failure keeps its
// *exec.ExitError.
func TestInteractiveRunDiscardStdout(t *testing.T) {
	// A shell stands in for the container engine. Docker runs "docker" from PATH.
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "docker"), []byte("#!/bin/sh\nexec /bin/sh \"$@\"\n"), 0o700))
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	run := map[string]func(context.Context, []string, runOptions) (string, error){
		"podman": (&Podman{command: "sh"}).run,
		"docker": (&Docker{}).run,
	}

	for name, engine := range run {
		t.Run(name, func(t *testing.T) {
			stdinR, stdinW := newPipe(t)
			_, err := stdinW.WriteString("typed\n")
			require.NoError(t, err)
			require.NoError(t, stdinW.Close())
			origStdin := os.Stdin
			t.Cleanup(func() { os.Stdin = origStdin }) //nolint:reassign // restore the real stdin
			os.Stdin = stdinR                          //nolint:reassign // run() passes os.Stdin to the engine

			stdout, stderr := captureOutput(t, func() {
				_, err = engine(t.Context(), []string{"-c", `echo out; read -r line; echo "warning: $line" >&2; exit 3`},
					runOptions{Interactive: true, DiscardStdout: true})
			})

			var exitErr *exec.ExitError
			require.ErrorAs(t, err, &exitErr)
			assert.Equal(t, 3, exitErr.ExitCode())
			assert.Empty(t, stdout)
			assert.Equal(t, "warning: typed\n", stderr)
		})
	}
}

// captureOutput runs fn with os.Stdout and os.Stderr connected to pipes and
// returns what was written to each. The original files are put back and the
// pipes closed even if the test stops early.
func captureOutput(t *testing.T, fn func()) (string, string) {
	t.Helper()

	outR, outW := newPipe(t)
	errR, errW := newPipe(t)

	origStdout, origStderr := os.Stdout, os.Stderr
	restore := func() {
		os.Stdout = origStdout //nolint:reassign // restore the real stdout
		os.Stderr = origStderr //nolint:reassign // restore the real stderr
	}
	t.Cleanup(restore)
	os.Stdout = outW //nolint:reassign // run() writes to os.Stdout
	os.Stderr = errW //nolint:reassign // run() writes to os.Stderr

	// Read while fn runs, so that a full pipe cannot block it.
	stdout := readAll(outR)
	stderr := readAll(errR)

	fn()

	restore()
	require.NoError(t, outW.Close())
	require.NoError(t, errW.Close())

	out, errOut := <-stdout, <-stderr
	require.NoError(t, out.err)
	require.NoError(t, errOut.err)

	return out.data, errOut.data
}

// newPipe returns both ends of a pipe that are closed when the test ends.
func newPipe(t *testing.T) (*os.File, *os.File) {
	t.Helper()

	r, w, err := os.Pipe()
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = r.Close()
		_ = w.Close()
	})

	return r, w
}

type readResult struct {
	data string
	err  error
}

// readAll reads r to the end in the background.
func readAll(r *os.File) <-chan readResult {
	out := make(chan readResult, 1)
	go func() {
		var buf bytes.Buffer
		_, err := buf.ReadFrom(r)
		out <- readResult{data: buf.String(), err: err}
	}()

	return out
}
