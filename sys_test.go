// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"testing"
)

func TestParseAgent(t *testing.T) {
	crash := "gui/501/com.mgremote.rustdesk = {\n\tactive count = 0\n\tstate = spawn scheduled\n\truns = 20\n\tlast exit code = 78: EX_CONFIG\n}"
	if got, want := parseAgent(crash), "spawn scheduled (salida 78: EX_CONFIG)"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	ok := "x = {\n\tstate = running\n\tlast exit code = (never exited)\n}"
	if got, want := parseAgent(ok), "running"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTargetUserEnv(t *testing.T) {
	// Un MGREMOTE_USER inexistente no debe romper nada: se usa el usuario actual.
	t.Setenv("MGREMOTE_USER", "usuario-que-no-existe-xyz")
	if u := targetUser(); u.home == "" && os.Getenv("HOME") != "" {
		t.Errorf("sin home: %+v", u)
	}
}
