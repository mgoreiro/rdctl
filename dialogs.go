// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

const (
	appAuthor = "Miguel Gonzalez Oreiro"
	appEmail  = "mgoreiro@gmail.com"
)

const appDesc = "Interfaz de texto para gestionar RustDesk en modo servidor en macOS: " +
	"iniciar, detener y reiniciar el servicio, instalar el arranque automático " +
	"(LaunchAgent de tu sesión), configurar tu servidor propio hbbs/hbbr y cambiar la contraseña permanente."

var keyLines = []string{
	"Tab           cambiar de ventana",
	"↑ ↓ PgUp PgDn mover / desplazar el registro",
	"Intro         ejecutar la acción seleccionada",
	"F2 (t)        cambiar de tema",
	"F3            refrescar el estado",
	"F4            instalar / quitar el arranque automático",
	"F5  F6        iniciar / detener el servicio",
	"F7  F8        servidor propio / contraseña (con sudo)",
	"i d r p c a   atajos de las acciones",
	"F10 / Alt-letra  menús",
	"Alt-X / q     salir",
	"",
	"En Mac, las teclas F pueden necesitar Fn.",
}

// sciterNotice es la atribución que exige el contrato de licencia de Sciter.
const sciterNotice = "This Application (or Component) uses Sciter Engine (http://sciter.com/), " +
	"copyright Terra Informatica Software, Inc."

const (
	dlgAbout = iota
	dlgKeys
	dlgForm
	dlgMsg
)

func (a *App) openDlg(kind int) {
	a.dlg, a.dlgKind, a.menuOpen = true, kind, false
}

func (a *App) closeDlg() { a.dlg, a.form, a.msgYes = false, nil, nil }

// msgBox muestra un mensaje modal; isErr lo pinta como error.
func (a *App) msgBox(title, text string, isErr bool) {
	a.msgTitle, a.msgText, a.msgErr, a.msgYes = title, text, isErr, nil
	a.openDlg(dlgMsg)
}

// confirm pregunta Sí/No y ejecuta yes si se acepta.
func (a *App) confirm(title, text string, yes func()) {
	a.msgTitle, a.msgText, a.msgErr, a.msgYes = title, text, false, yes
	a.openDlg(dlgMsg)
}

// wrap parte un texto en líneas de como mucho w runas, respetando saltos y sangrías.
func wrap(s string, w int) []string {
	var out []string
	for _, ln := range strings.Split(strings.ReplaceAll(s, "\r", ""), "\n") {
		rs := []rune(ln)
		if len(rs) <= w {
			out = append(out, ln)
			continue
		}
		indent := ""
		for _, r := range ln {
			if r != ' ' {
				break
			}
			indent += " "
		}
		cur := ""
		for _, word := range strings.Fields(ln) {
			switch {
			case cur == "":
				cur = indent + word
			case len([]rune(cur))+1+len([]rune(word)) <= w:
				cur += " " + word
			default:
				out = append(out, cur)
				cur = indent + word
			}
		}
		if cur != "" {
			out = append(out, cur)
		}
	}
	return out
}

func (a *App) dialogBox(c *canvas, w, h int, title string) rect {
	r := rect{(a.W - w) / 2, max(1, (a.H-h)/2), w, h}
	c.fill(r, ' ', stDlg)
	c.frame(r, stDlg.Bold(true), true)
	t := " " + title + " "
	c.str(r.x+(w-len([]rune(t)))/2, r.y, t, stDlg)
	c.shadow(r)
	return r
}

// buttons dibuja botones centrados en la fila y y registra sus zonas de clic.
func (a *App) buttons(c *canvas, r rect, y int, labels []string, acts []func()) {
	total := -2
	for _, l := range labels {
		total += hotLen(l) + 4 + 1 + 2
	}
	x := r.x + (r.w-total)/2
	for i, l := range labels {
		br := c.button(x, y, l)
		a.dlgBtns = append(a.dlgBtns, hit{br, acts[i]})
		x += br.w + 1 + 2
	}
}

func (a *App) drawDialog(c *canvas) {
	a.dlgBtns = a.dlgBtns[:0]
	switch a.dlgKind {
	case dlgKeys:
		a.drawKeys(c)
	case dlgForm:
		a.drawForm(c)
	case dlgMsg:
		a.drawMsg(c)
	default:
		a.drawAbout(c)
	}
}

func (a *App) drawAbout(c *canvas) {
	w := min(68, a.W-2)
	body := wrap(appDesc, w-6)
	info := []string{
		"Autor        " + appAuthor,
		"Correo       " + appEmail,
		"Config       " + trunc(cfgPath(), w-6-13),
		"Tema         " + a.theme,
	}
	notice := wrap(sciterNotice, w-6)
	h := len(body) + len(info) + len(notice) + 9
	r := a.dialogBox(c, w, h, "mgremote v"+version)
	y := r.y + 2
	for _, l := range body {
		c.str(r.x+3, y, l, stDlg)
		y++
	}
	y++
	for _, l := range info {
		c.str(r.x+3, y, l[:13], sty(cBlue, cLGray).Bold(true))
		c.strMax(r.x+3+13, y, w-6-13, l[13:], stDlg, false)
		y++
	}
	y++
	for _, l := range notice {
		c.str(r.x+3, y, l, sty(cDGray, cLGray))
		y++
	}
	y++
	a.buttons(c, r, y,
		[]string{"~T~eclas", "~A~ceptar"},
		[]func(){func() { a.openDlg(dlgKeys) }, a.closeDlg})
}

func (a *App) drawKeys(c *canvas) {
	lines := append([]string{}, keyLines...)
	for _, wn := range a.warns {
		lines = append(lines, "! "+trunc(wn, 50))
	}
	w := min(60, a.W-2)
	r := a.dialogBox(c, w, len(lines)+6, "Teclas")
	for i, l := range lines {
		c.strMax(r.x+3, r.y+2+i, w-6, l, stDlg, false)
	}
	a.buttons(c, r, r.y+r.h-3, []string{"~A~ceptar"}, []func(){a.closeDlg})
}

func (a *App) drawMsg(c *canvas) {
	w := min(66, a.W-2)
	lines := wrap(a.msgText, w-6)
	h := len(lines) + 7
	r := a.dialogBox(c, w, h, a.msgTitle)
	st := stDlg
	if a.msgErr {
		st = sty(cRed, cLGray).Bold(true)
	}
	for i, l := range lines {
		c.str(r.x+3, r.y+2+i, l, st)
	}
	if a.msgYes != nil {
		yes := a.msgYes
		a.buttons(c, r, r.y+h-3, []string{"~S~í", "~N~o"},
			[]func(){func() { a.closeDlg(); yes() }, a.closeDlg})
		return
	}
	a.buttons(c, r, r.y+h-3, []string{"~A~ceptar"}, []func(){a.closeDlg})
}

func (a *App) dlgKey(e *tcell.EventKey) {
	if a.dlgKind == dlgForm {
		a.formKey(e)
		return
	}
	if a.dlgKind == dlgMsg && a.msgYes != nil {
		switch e.Key() {
		case tcell.KeyEnter:
			yes := a.msgYes
			a.closeDlg()
			yes()
		case tcell.KeyEsc:
			a.closeDlg()
		case tcell.KeyRune:
			switch lower(e.Rune()) {
			case 's':
				yes := a.msgYes
				a.closeDlg()
				yes()
			case 'n':
				a.closeDlg()
			}
		}
		return
	}
	switch e.Key() {
	case tcell.KeyEnter, tcell.KeyEsc:
		a.closeDlg()
	case tcell.KeyRune:
		r := lower(e.Rune())
		switch {
		case r == 'a' || r == ' ':
			a.closeDlg()
		case r == 't' && a.dlgKind == dlgAbout:
			a.openDlg(dlgKeys)
		}
	}
}

// ---- Formulario genérico ----

// form es un diálogo con campos de texto (algunos enmascarados) y los botones Aceptar/Cancelar.
type form struct {
	title  string
	labels []string
	vals   [][]rune
	masked []bool
	hints  []string
	focus  int // 0..n-1 campos; n Aceptar; n+1 Cancelar
	msg    string
	rects  []rect
	cx, cy int
	// onOK recibe los valores; devuelve un texto de error (el formulario sigue abierto) o "".
	onOK func(v []string) string
}

func (a *App) formSubmit() {
	f := a.form
	if f == nil {
		return
	}
	v := make([]string, len(f.vals))
	for i := range v {
		v[i] = string(f.vals[i])
	}
	if msg := f.onOK(v); msg != "" {
		f.msg = msg
		return
	}
	a.closeDlg()
}

func (a *App) formKey(e *tcell.EventKey) {
	f := a.form
	if f == nil {
		a.closeDlg()
		return
	}
	n := len(f.vals)
	press := func() {
		if f.focus == n {
			a.formSubmit()
		} else {
			a.closeDlg()
		}
	}
	switch e.Key() {
	case tcell.KeyEsc:
		a.closeDlg()
	case tcell.KeyTab, tcell.KeyDown:
		f.focus = (f.focus + 1) % (n + 2)
	case tcell.KeyBacktab, tcell.KeyUp:
		f.focus = (f.focus + n + 1) % (n + 2)
	case tcell.KeyLeft:
		if f.focus > n {
			f.focus--
		}
	case tcell.KeyRight:
		if f.focus >= n && f.focus < n+1 {
			f.focus++
		}
	case tcell.KeyEnter:
		switch {
		case f.focus < n-1:
			f.focus++
		case f.focus == n-1:
			a.formSubmit()
		default:
			press()
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f.focus < n && len(f.vals[f.focus]) > 0 {
			f.vals[f.focus] = f.vals[f.focus][:len(f.vals[f.focus])-1]
		}
	case tcell.KeyCtrlU:
		if f.focus < n {
			f.vals[f.focus] = nil
		}
	case tcell.KeyRune:
		if f.focus < n {
			f.vals[f.focus] = append(f.vals[f.focus], e.Rune())
		} else if e.Rune() == ' ' {
			press()
		}
	}
}

func (a *App) drawForm(c *canvas) {
	f := a.form
	if f == nil {
		return
	}
	n := len(f.vals)
	w := min(70, a.W-2)
	h := 2*n + len(f.hints) + 8
	r := a.dialogBox(c, w, h, f.title)
	lw := 20
	fx, fw := r.x+3+lw, w-3-lw-3
	f.rects = f.rects[:0]
	for i, l := range f.labels {
		y := r.y + 2 + i*2
		c.str(r.x+3, y, l, stDlg)
		st := stText
		if f.focus == i {
			st = stSel
		}
		c.fill(rect{fx, y, fw, 1}, ' ', st)
		txt := f.vals[i]
		if f.masked[i] {
			txt = []rune(strings.Repeat("*", len(txt)))
		}
		if len(txt) > fw-1 {
			txt = txt[len(txt)-(fw-1):]
		}
		c.str(fx, y, string(txt), st)
		f.rects = append(f.rects, rect{fx, y, fw, 1})
		if f.focus == i {
			f.cx, f.cy = fx+len(txt), y
		}
	}
	msgSt := sty(cRed, cLGray).Bold(true)
	for i, l := range wrap(f.msg, w-6) {
		if i < 2 {
			c.str(r.x+3, r.y+2+2*n+i, l, msgSt)
		}
	}
	for i, hl := range f.hints {
		c.strMax(r.x+3, r.y+2+2*n+2+i, w-6, hl, sty(cDGray, cLGray), false)
	}
	by := r.y + h - 3
	a.buttons(c, r, by, []string{"Aceptar", "Cancelar"},
		[]func(){a.formSubmit, a.closeDlg})
	if f.focus >= n && f.focus-n < len(a.dlgBtns) {
		c.put(a.dlgBtns[f.focus-n].r.x-1, by, '►', stDlg.Bold(true))
	}
}
