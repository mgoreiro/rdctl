// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// palette: los 13 colores nombrados al estilo VGA de los que derivan todos los estilos.
type palette struct {
	black, blue, green, cyan, red, lgray, dgray tcell.Color
	lblue, lgreen, lcyan, lred, yellow, white   tcell.Color
}

type theme struct {
	name  string
	label string
	pal   palette
}

func pc(n int) tcell.Color { return tcell.PaletteColor(n) }

// mono genera una paleta monocroma (fósforo) a partir de un color base.
func mono(r, g, b float64) palette {
	l := func(f float64) tcell.Color { return rgb(int32(r*f), int32(g*f), int32(b*f)) }
	return palette{
		black: l(0), blue: l(0.05), green: l(0.4), cyan: l(0.6), red: l(0.22),
		lgray: l(0.75), dgray: l(0.3), lblue: l(0.35), lgreen: l(1), lcyan: l(0.9),
		lred: l(1), yellow: l(0.8), white: l(1),
	}
}

// Temas integrados ("auto" se resuelve según los colores del terminal).
var themes = []theme{
	{"turbo", "Turbo Vision (24 bits)", palette{
		rgb(0, 0, 0), rgb(0, 0, 170), rgb(0, 170, 0), rgb(0, 170, 170), rgb(170, 0, 0),
		rgb(170, 170, 170), rgb(85, 85, 85), rgb(85, 85, 255), rgb(85, 255, 85),
		rgb(85, 255, 255), rgb(255, 85, 85), rgb(255, 255, 85), rgb(255, 255, 255)}},
	{"xterm256", "Paleta fija xterm-256", palette{
		pc(16), pc(19), pc(34), pc(37), pc(124), pc(248), pc(240),
		pc(63), pc(83), pc(87), pc(203), pc(227), pc(231)}},
	{"ansi", "ANSI 16 (colores del terminal)", palette{
		tcell.ColorBlack, tcell.ColorNavy, tcell.ColorGreen, tcell.ColorTeal, tcell.ColorMaroon,
		tcell.ColorSilver, tcell.ColorGray, tcell.ColorBlue, tcell.ColorLime,
		tcell.ColorAqua, tcell.ColorRed, tcell.ColorYellow, tcell.ColorWhite}},
	{"ambar", "Fósforo ámbar", mono(255, 176, 0)},
	{"verde", "Fósforo verde", mono(60, 255, 90)},
	{"oscuro", "Oscuro moderno", palette{
		rgb(0, 0, 0), rgb(26, 27, 38), rgb(115, 190, 115), rgb(122, 162, 247), rgb(200, 50, 70),
		rgb(192, 196, 208), rgb(86, 95, 137), rgb(70, 80, 110), rgb(158, 206, 106),
		rgb(125, 207, 255), rgb(247, 118, 142), rgb(224, 175, 104), rgb(220, 223, 228)}},
}

// defaultTheme se usa si no hay --theme, RDCTL_THEME ni tema guardado.
const defaultTheme = "auto"

func (p *palette) slot(name string) *tcell.Color {
	switch name {
	case "black":
		return &p.black
	case "blue":
		return &p.blue
	case "green":
		return &p.green
	case "cyan":
		return &p.cyan
	case "red":
		return &p.red
	case "lgray":
		return &p.lgray
	case "dgray":
		return &p.dgray
	case "lblue":
		return &p.lblue
	case "lgreen":
		return &p.lgreen
	case "lcyan":
		return &p.lcyan
	case "lred":
		return &p.lred
	case "yellow":
		return &p.yellow
	case "white":
		return &p.white
	}
	return nil
}

func setPalette(p palette) {
	cBlack, cBlue, cGreen, cCyan, cRed, cLGray, cDGray = p.black, p.blue, p.green, p.cyan, p.red, p.lgray, p.dgray
	cLBlue, cLGreen, cLCyan, cLRed, cYellow, cWhite = p.lblue, p.lgreen, p.lcyan, p.lred, p.yellow, p.white
	rebuildStyles()
}

// parseColor acepta "#rrggbb" o un índice 0-255 de la paleta del terminal.
func parseColor(s string) (tcell.Color, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return 0, err
		}
		return rgb(int32(v>>16), int32(v>>8&0xff), int32(v&0xff)), nil
	}
	if n, err := strconv.Atoi(s); err == nil && n >= 0 && n <= 255 {
		return pc(n), nil
	}
	return 0, fmt.Errorf("color no válido %q (use #rrggbb o 0-255)", s)
}

// autoTheme elige según los colores que soporta el terminal.
func autoTheme(ncolors int) string {
	switch {
	case ncolors >= 1<<24:
		return "turbo"
	case ncolors >= 256:
		return "xterm256"
	}
	return "ansi"
}

func findTheme(name string) *theme {
	for i := range themes {
		if themes[i].name == name {
			return &themes[i]
		}
	}
	return nil
}

// resolvePalette devuelve la paleta del tema (con los colores personalizados encima).
func resolvePalette(name string, ncolors int, overrides map[string]string) (palette, string, []string) {
	if name == "" {
		name = defaultTheme
	}
	real := name
	if name == "auto" {
		real = autoTheme(ncolors)
	}
	t := findTheme(real)
	var warns []string
	if t == nil {
		warns = append(warns, "tema desconocido: "+name)
		t = findTheme(autoTheme(ncolors))
		name = "auto"
	}
	p := t.pal
	for k, v := range overrides {
		slot := p.slot(strings.ToLower(k))
		if slot == nil {
			warns = append(warns, "color desconocido: "+k)
			continue
		}
		c, err := parseColor(v)
		if err != nil {
			warns = append(warns, k+": "+err.Error())
			continue
		}
		*slot = c
	}
	return p, name, warns
}

// ---- Configuración de usuario (tema elegido y colores propios) ----

type userCfg struct {
	Theme  string            `json:"theme,omitempty"`
	Colors map[string]string `json:"colors,omitempty"`
}

// cfgPath devuelve la configuración del usuario real (con sudo, no la de root).
func cfgPath() string { return cfgPathFor("rdctl") }

// cfgPathFor permite también localizar la configuración del nombre anterior (mgremote).
func cfgPathFor(app string) string {
	home := targetUser().home
	if home == "" {
		return ""
	}
	dir := filepath.Join(home, ".config")
	if runtime.GOOS == "darwin" {
		dir = filepath.Join(home, "Library", "Application Support")
	}
	return filepath.Join(dir, app, "config.json")
}

func loadUserCfg() userCfg {
	var u userCfg
	// Si aún no hay configuración nueva, se hereda la de mgremote (el tema elegido).
	for _, p := range []string{cfgPath(), cfgPathFor(oldName)} {
		if p == "" {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && json.Unmarshal(b, &u) == nil {
			break
		}
	}
	return u
}

func saveUserCfg(u userCfg) error {
	p := cfgPath()
	if p == "" {
		return fmt.Errorf("sin directorio de configuración")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(u, "", "  ")
	if err := os.WriteFile(p, b, 0o600); err != nil {
		return err
	}
	// Con sudo el fichero se crea como root dentro de la carpeta del usuario: se le devuelve.
	chownUser(filepath.Dir(p))
	chownUser(p)
	return nil
}
