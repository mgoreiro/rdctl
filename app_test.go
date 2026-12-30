// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func newTestApp(t *testing.T, w, h int) *App {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	t.Cleanup(s.Fini)
	a := newApp(s, "/Applications/RustDesk.app/Contents/MacOS/rustdesk", "turbo")
	a.st = status{binOK: true, running: true, pids: []string{"4242"}, installed: true,
		agent: "running", id: "123456789", isRoot: false}
	a.have = true
	a.log = []string{
		"INFO:TIS: scaleFactor 1",
		"INFO:TIS: current platform: OSX",
		"[2026-12-30 09:00:01] WARN rendezvous: reintentando",
		"[2026-12-30 09:00:02] ERROR no se pudo abrir el socket",
		"Servicio registrado en arteixo.mooo.com",
	}
	return a
}

func dump(a *App) string {
	cells, w, h := a.s.(tcell.SimulationScreen).GetContents()
	var b strings.Builder
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := cells[y*w+x]
			if len(c.Runes) == 0 {
				b.WriteRune(' ')
			} else {
				b.WriteRune(c.Runes[0])
			}
		}
		b.WriteRune('\n')
	}
	return b.String()
}

func frame(a *App) string {
	a.layout()
	a.draw()
	return dump(a)
}

func TestRender(t *testing.T) {
	a := newTestApp(t, 100, 30)
	out := frame(a)
	t.Log("\n" + out)
	for _, want := range []string{"Acciones", "Estado", "Registro", "Iniciar servicio",
		"123456789", "LaunchAgent: running", "Desinstalar arranque automático", "● en ejecución", "Alt-X Salir", "ERROR no se pudo"} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en la pantalla", want)
		}
	}
}

func TestMenusAndDialogs(t *testing.T) {
	a := newTestApp(t, 100, 30)
	a.layout()
	a.openMenu(1)
	out := frame(a)
	t.Log("\n" + out)
	if !strings.Contains(out, "Reiniciar servicio") {
		t.Error("el menú Servicio no se dibuja")
	}
	a.menuOpen = false
	a.openDlg(dlgAbout)
	out = frame(a)
	t.Log("\n" + out)
	if !strings.Contains(out, "mgremote v"+version) {
		t.Error("el diálogo Acerca de no se dibuja")
	}
}

func TestAllThemesDraw(t *testing.T) {
	a := newTestApp(t, 80, 24)
	for _, n := range append([]string{"auto"}, func() []string {
		var r []string
		for _, th := range themes {
			r = append(r, th.name)
		}
		return r
	}()...) {
		a.applyTheme(n, false)
		if a.theme == "" {
			t.Fatalf("tema %s sin resolver", n)
		}
		frame(a)
	}
}

func TestNeedRootDialog(t *testing.T) {
	a := newTestApp(t, 100, 30)
	euid = func() int { return 501 }
	a.openPasswordForm()
	if !a.dlg || a.dlgKind != dlgMsg {
		t.Fatal("sin root debe avisar, no abrir el formulario")
	}
	t.Log("\n" + frame(a))
}

func typeKeys(a *App, s string) {
	for _, r := range s {
		a.onKey(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
}

func TestPasswordForm(t *testing.T) {
	euid = func() int { return 0 }
	t.Cleanup(func() { euid = osEuid })
	a := newTestApp(t, 100, 30)
	a.openPasswordForm()
	if a.dlgKind != dlgForm || a.form == nil {
		t.Fatal("no se abrió el formulario")
	}
	typeKeys(a, "corta")
	a.onKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0)) // al 2.º campo
	typeKeys(a, "corta")
	a.onKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0)) // enviar
	if !strings.Contains(a.form.msg, "al menos 8") {
		t.Errorf("debía rechazar la contraseña corta, msg=%q", a.form.msg)
	}
	t.Log("\n" + frame(a))
	// Corrige: contraseñas distintas
	a.form.vals[0], a.form.vals[1] = []rune("largaclave1"), []rune("largaclave2")
	a.formSubmit()
	if !strings.Contains(a.form.msg, "no coinciden") {
		t.Errorf("debía detectar que no coinciden, msg=%q", a.form.msg)
	}
	// El texto de la contraseña no debe aparecer en pantalla.
	if strings.Contains(frame(a), "largaclave") {
		t.Error("la contraseña se muestra en claro")
	}
}

func TestServerFormEmpty(t *testing.T) {
	euid = func() int { return 0 }
	t.Cleanup(func() { euid = osEuid })
	a := newTestApp(t, 100, 30)
	a.openServerForm()
	a.formSubmit()
	if !strings.Contains(a.form.msg, "al menos un campo") {
		t.Errorf("msg=%q", a.form.msg)
	}
	t.Log("\n" + frame(a))
}

func TestSmallTerminal(t *testing.T) {
	a := newTestApp(t, 50, 15)
	if !strings.Contains(frame(a), "demasiado pequeña") {
		t.Error("debe avisar de terminal pequeña")
	}
}

// En ningún tema el texto puede quedar del mismo color que su fondo.
func TestThemesReadable(t *testing.T) {
	a := newTestApp(t, 80, 24)
	pairs := map[string]*tcell.Style{"texto": &stText, "seleccion": &stSel, "menu": &stMenu,
		"dialogo": &stDlg, "boton": &stBtn, "etiqueta": &stLabel, "ok": &stOK, "error": &stBad}
	for _, th := range themes {
		a.applyTheme(th.name, false)
		for n, st := range pairs {
			fg, bg, _ := st.Decompose()
			if fg == bg {
				t.Errorf("tema %s: %s tiene el mismo color de texto y de fondo", th.name, n)
			}
		}
	}
}

func TestTruncLeft(t *testing.T) {
	if got := truncLeft("/Applications/RustDesk.app/rustdesk", 12); got != "…pp/rustdesk" {
		t.Errorf("got %q", got)
	}
	if got := truncLeft("corto", 12); got != "corto" {
		t.Errorf("got %q", got)
	}
}

func TestCLI(t *testing.T) {
	if !isCommand([]string{"status"}) || isCommand([]string{"--theme", "x"}) || isCommand(nil) {
		t.Error("isCommand falla")
	}
	if checkPassword("corta") == nil || checkPassword("suficiente") != nil {
		t.Error("checkPassword falla")
	}
	if runCLI([]string{"version"}) != 0 || runCLI([]string{"help"}) != 0 {
		t.Error("version/help deben salir con 0")
	}
	if runCLI([]string{"comando-raro"}) != 2 {
		t.Error("un comando desconocido debe salir con 2")
	}
	euid = func() int { return 501 }
	t.Cleanup(func() { euid = osEuid })
	if runCLI([]string{"configure", "--server", "x"}) != 1 || runCLI([]string{"setup"}) != 1 {
		t.Error("sin root, configure y setup deben fallar con 1")
	}
}

// El contrato de Sciter exige la atribución en la ventana «Acerca de».
func TestAboutHasSciterNotice(t *testing.T) {
	a := newTestApp(t, 100, 30)
	a.openDlg(dlgAbout)
	out := frame(a)
	t.Log("\n" + out)
	for _, want := range []string{"uses Sciter Engine", "(http://sciter.com/)", "Informatica", "Inc."} {
		if !strings.Contains(out, want) {
			t.Errorf("falta %q en «Acerca de»", want)
		}
	}
}
