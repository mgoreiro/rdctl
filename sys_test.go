// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseAgent(t *testing.T) {
	crash := "gui/501/com.rdctl.rustdesk = {\n\tactive count = 0\n\tstate = spawn scheduled\n\truns = 20\n\tlast exit code = 78: EX_CONFIG\n}"
	if got, want := parseAgent(crash), "spawn scheduled (salida 78: EX_CONFIG)"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	ok := "x = {\n\tstate = running\n\tlast exit code = (never exited)\n}"
	if got, want := parseAgent(ok), "running"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestTargetUserEnv(t *testing.T) {
	// Un RDCTL_USER inexistente no debe romper nada: se usa el usuario actual.
	t.Setenv("RDCTL_USER", "usuario-que-no-existe-xyz")
	if u := targetUser(); u.home == "" && os.Getenv("HOME") != "" {
		t.Errorf("sin home: %+v", u)
	}
}

// Con el nombre anterior (mgremote) la configuración y el agente quedan migrados.
func TestMigrateOld(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("RDCTL_USER", "")
	t.Setenv("MGREMOTE_USER", "")
	t.Setenv("SUDO_USER", "")

	// Config antigua con el tema elegido: se hereda si no hay config nueva.
	old := cfgPathFor(oldName)
	if err := os.MkdirAll(filepath.Dir(old), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(old, []byte(`{"theme":"ambar"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := loadUserCfg().Theme; got != "ambar" {
		t.Errorf("no hereda el tema antiguo: %q", got)
	}
	// La nueva tiene prioridad.
	if err := saveUserCfg(userCfg{Theme: "verde"}); err != nil {
		t.Fatal(err)
	}
	if got := loadUserCfg().Theme; got != "verde" {
		t.Errorf("la config nueva debe ganar: %q", got)
	}

	// Plist y log antiguos desaparecen.
	la := filepath.Join(home, "Library", "LaunchAgents")
	lg := filepath.Join(home, "Library", "Logs")
	for _, d := range []string{la, lg} {
		_ = os.MkdirAll(d, 0o755)
	}
	oldPlist := filepath.Join(la, oldLabel+".plist")
	oldLog := filepath.Join(lg, oldName+"-rustdesk.log")
	_ = os.WriteFile(oldPlist, []byte("x"), 0o644)
	_ = os.WriteFile(oldLog, []byte("x"), 0o644)
	if err := migrateOld(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{oldPlist, oldLog} {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("sigue existiendo %s", p)
		}
	}
}
