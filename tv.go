// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Paleta VGA clásica de Turbo Vision.
func rgb(r, g, b int32) tcell.Color { return tcell.NewRGBColor(r, g, b) }

// Los colores y estilos se asignan en setPalette (theme.go).
var (
	cBlack, cBlue, cGreen, cCyan, cRed, cLGray, cDGray tcell.Color
	cLBlue, cLGreen, cLCyan, cLRed, cYellow, cWhite    tcell.Color
)

func sty(fg, bg tcell.Color) tcell.Style {
	return tcell.StyleDefault.Foreground(fg).Background(bg)
}

var (
	stDesktop, stMenu, stMenuHot, stMenuSel, stMenuSelH tcell.Style
	stText, stLabel, stOK, stWarn, stBad, stDim, stHdr  tcell.Style
	stSel, stFrame, stFrameAct, stTitleAct, stGrid      tcell.Style
	stDlg, stBtn, stBtnSh, stShadow                     tcell.Style
)

func rebuildStyles() {
	stDesktop = sty(cBlue, cLGray)
	stMenu = sty(cBlack, cLGray)
	stMenuHot = sty(cRed, cLGray)
	stMenuSel = sty(cBlack, cGreen)
	stMenuSelH = sty(cRed, cGreen)

	stText = sty(cWhite, cBlue)
	stLabel = sty(cLCyan, cBlue)
	stOK = sty(cLGreen, cBlue)
	stWarn = sty(cYellow, cBlue)
	stBad = sty(cLRed, cBlue)
	stDim = sty(cLGray, cBlue)
	stHdr = sty(cYellow, cBlue).Bold(true)
	stSel = sty(cBlack, cCyan)
	stFrame = sty(cLGray, cBlue)
	stFrameAct = sty(cWhite, cBlue).Bold(true)
	stTitleAct = sty(cBlack, cLGray)
	stGrid = sty(cLBlue, cBlue)

	stDlg = sty(cBlack, cLGray)
	stBtn = sty(cBlack, cGreen)
	stBtnSh = sty(cBlack, cLGray)
	stShadow = sty(cDGray, cBlack)
}

type rect struct{ x, y, w, h int }

func (r rect) contains(x, y int) bool {
	return x >= r.x && x < r.x+r.w && y >= r.y && y < r.y+r.h
}

func inner(r rect) rect { return rect{r.x + 1, r.y + 1, r.w - 2, r.h - 2} }

func (r rect) isect(o rect) rect {
	x0, y0 := max(r.x, o.x), max(r.y, o.y)
	x1, y1 := min(r.x+r.w, o.x+o.w), min(r.y+r.h, o.y+o.h)
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	return rect{x0, y0, x1 - x0, y1 - y0}
}

// canvas: pantalla con región de recorte.
type canvas struct {
	s    tcell.Screen
	clip rect
}

func (c *canvas) sub(r rect) *canvas { return &canvas{c.s, c.clip.isect(r)} }

func (c *canvas) put(x, y int, r rune, st tcell.Style) {
	if !c.clip.contains(x, y) {
		return
	}
	c.s.SetContent(x, y, r, nil, st)
}

func (c *canvas) str(x, y int, s string, st tcell.Style) int {
	for _, r := range s {
		c.put(x, y, r, st)
		x++
	}
	return x
}

// strMax escribe truncando con '…'; alinea a la derecha si right.
func (c *canvas) strMax(x, y, w int, s string, st tcell.Style, right bool) {
	rs := []rune(s)
	if w <= 0 {
		return
	}
	if len(rs) > w {
		rs = append(rs[:w-1], '…')
	}
	if right {
		x += w - len(rs)
	}
	for _, r := range rs {
		c.put(x, y, r, st)
		x++
	}
}

func (c *canvas) fill(r rect, ch rune, st tcell.Style) {
	for y := r.y; y < r.y+r.h; y++ {
		for x := r.x; x < r.x+r.w; x++ {
			c.put(x, y, ch, st)
		}
	}
}

// hot escribe texto con marcas ~X~ para teclas rápidas.
func (c *canvas) hot(x, y int, s string, st, hs tcell.Style) int {
	in := false
	for _, r := range s {
		if r == '~' {
			in = !in
			continue
		}
		if in {
			c.put(x, y, r, hs)
		} else {
			c.put(x, y, r, st)
		}
		x++
	}
	return x
}

func hotLen(s string) int { return len([]rune(strings.ReplaceAll(s, "~", ""))) }

func hotKey(s string) rune {
	i := strings.IndexByte(s, '~')
	if i < 0 || i+1 >= len(s) {
		return 0
	}
	return []rune(strings.ToLower(s[i+1:]))[0]
}

func (c *canvas) frame(r rect, st tcell.Style, double bool) {
	h, v, tl, tr, bl, br := '─', '│', '┌', '┐', '└', '┘'
	if double {
		h, v, tl, tr, bl, br = '═', '║', '╔', '╗', '╚', '╝'
	}
	for x := r.x + 1; x < r.x+r.w-1; x++ {
		c.put(x, r.y, h, st)
		c.put(x, r.y+r.h-1, h, st)
	}
	for y := r.y + 1; y < r.y+r.h-1; y++ {
		c.put(r.x, y, v, st)
		c.put(r.x+r.w-1, y, v, st)
	}
	c.put(r.x, r.y, tl, st)
	c.put(r.x+r.w-1, r.y, tr, st)
	c.put(r.x, r.y+r.h-1, bl, st)
	c.put(r.x+r.w-1, r.y+r.h-1, br, st)
}

// shadow oscurece 2 columnas a la derecha y 1 fila debajo, como Turbo Vision.
func (c *canvas) shadow(r rect) {
	dim := func(x, y int) {
		if !c.clip.contains(x, y) {
			return
		}
		ch, _, _, _ := c.s.GetContent(x, y)
		if ch == 0 {
			ch = ' '
		}
		c.s.SetContent(x, y, ch, nil, stShadow)
	}
	for y := r.y + 1; y < r.y+r.h+1; y++ {
		dim(r.x+r.w, y)
		dim(r.x+r.w+1, y)
	}
	for x := r.x + 2; x < r.x+r.w; x++ {
		dim(x, r.y+r.h)
	}
}

// button dibuja un botón verde con sombra. Devuelve su rect (sin sombra).
func (c *canvas) button(x, y int, label string) rect {
	w := hotLen(label) + 4
	c.fill(rect{x, y, w, 1}, ' ', stBtn)
	c.hot(x+2, y, label, stBtn, sty(cYellow, cGreen))
	c.put(x+w, y, '▄', stBtnSh)
	for i := 1; i <= w; i++ {
		c.put(x+i, y+1, '▀', stBtnSh)
	}
	return rect{x, y, w, 1}
}
