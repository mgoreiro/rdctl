// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/gdamore/tcell/v2"
)

// version se sobrescribe al compilar: -ldflags "-X main.version=1.2.3".
var version = "0.2.0"

type winID int

const (
	wActions winID = iota
	wStatus
	wLog
	nWins
)

type Win struct {
	id    winID
	title string
	r     rect
}

type menuItem struct {
	label, key string
	act        func()
	sep        bool
}

type menuDef struct {
	title string
	items []menuItem
}

type hit struct {
	r   rect
	act func()
}

// statusEvent lleva a la interfaz el estado leído en segundo plano.
type statusEvent struct {
	t  time.Time
	st status
}

func (e *statusEvent) When() time.Time { return e.t }

// doneEvent avisa de que ha terminado una operación en segundo plano.
type doneEvent struct {
	t   time.Time
	ok  string
	err error
}

func (e *doneEvent) When() time.Time { return e.t }

type App struct {
	s          tcell.Screen
	bin        string
	W, H       int
	wins       [nWins]*Win
	focus      winID
	st         status
	have       bool
	busy       string
	refreshing atomic.Bool
	stAt       time.Time
	sel        int
	actHits    []hit
	log        []string
	logOff     int // líneas desplazadas desde el final (0 = siguiendo)
	logAt      time.Time
	menus      []menuDef
	menuOpen   bool
	menuIdx    int
	itemIdx    int
	menuX      []int
	dropR      rect
	dlg        bool
	dlgKind    int
	dlgBtns    []hit
	form       *form
	msgTitle   string
	msgText    string
	msgErr     bool
	msgYes     func()
	flash      string
	flashErr   bool
	flashUntil time.Time
	statusHits []hit
	prevBtn    tcell.ButtonMask
	quit       bool
	user       userCfg
	theme      string
	warns      []string
}

func newApp(s tcell.Screen, bin, themeName string) *App {
	a := &App{s: s, bin: bin, focus: wActions}
	titles := [nWins]string{"Acciones", "Estado", "Registro"}
	for i := range a.wins {
		a.wins[i] = &Win{id: winID(i), title: titles[i]}
	}
	a.user = loadUserCfg()
	a.applyTheme(firstNonEmpty(themeName, a.user.Theme), false)
	return a
}

// ---- Menús y acciones ----

func (a *App) buildMenus() {
	auto := "Instalar ~a~rranque automático"
	if a.st.installed {
		auto = "Desinstalar ~a~rranque automático"
	}
	a.menus = []menuDef{
		{"~A~rchivo", []menuItem{
			{label: "~R~efrescar", key: "F3", act: a.refreshAsync},
			{sep: true},
			{label: "~S~alir", key: "Alt-X", act: func() { a.quit = true }},
		}},
		{"~S~ervicio", []menuItem{
			{label: "~I~niciar servicio", key: "F5", act: a.doStart},
			{label: "~D~etener servicio", key: "F6", act: a.doStop},
			{label: "~R~einiciar servicio", act: a.doRestart},
			{sep: true},
			{label: "Servidor ~p~ropio (hbbs/hbbr)...", key: "F7", act: a.openServerForm},
			{label: "~C~ontraseña permanente...", key: "F8", act: a.openPasswordForm},
			{sep: true},
			{label: auto, key: "F4", act: a.doAutostart},
		}},
		{"~T~ema", a.themeItems()},
		{"A~y~uda", []menuItem{
			{label: "~T~eclas", act: func() { a.openDlg(dlgKeys) }},
			{label: "~A~cerca de...", key: "F1", act: func() { a.openDlg(dlgAbout) }},
		}},
	}
}

// actions son las entradas del menú Servicio, que también llenan la ventana de acciones.
func (a *App) actions() []menuItem { return a.menus[1].items }

func (a *App) themeItems() []menuItem {
	names := []string{"auto"}
	labels := []string{"Auto (según terminal)"}
	for _, t := range themes {
		names = append(names, t.name)
		labels = append(labels, t.label)
	}
	var items []menuItem
	for i, n := range names {
		n := n
		mark := "  "
		if n == a.theme {
			mark = "• "
		}
		items = append(items, menuItem{
			label: fmt.Sprintf("~%d~ %s%s", i+1, mark, labels[i]),
			act:   func() { a.applyTheme(n, true) },
		})
	}
	return items
}

func (a *App) applyTheme(name string, save bool) {
	p, nm, warns := resolvePalette(name, a.s.Colors(), a.user.Colors)
	setPalette(p)
	a.theme, a.warns = nm, warns
	if save {
		a.user.Theme = nm
		if err := saveUserCfg(a.user); err != nil {
			a.warns = append(a.warns, "no se pudo guardar: "+err.Error())
		}
	}
}

func (a *App) nextTheme() {
	order := []string{"auto"}
	for _, t := range themes {
		order = append(order, t.name)
	}
	for i, n := range order {
		if n == a.theme {
			a.applyTheme(order[(i+1)%len(order)], true)
			return
		}
	}
	a.applyTheme("auto", true)
}

func (a *App) setFlash(msg string, isErr bool) {
	a.flash, a.flashErr, a.flashUntil = msg, isErr, time.Now().Add(8*time.Second)
}

// async ejecuta f en segundo plano: launchctl puede tardar y la interfaz no debe congelarse.
func (a *App) async(what string, f func() error, ok string) {
	if a.busy != "" {
		a.setFlash("Ya hay una operación en curso: "+a.busy, true)
		return
	}
	a.busy = what
	go func() {
		err := f()
		_ = a.s.PostEvent(&doneEvent{t: time.Now(), ok: ok, err: err})
	}()
}

func (a *App) refreshAsync() {
	if !a.refreshing.CompareAndSwap(false, true) {
		return
	}
	a.stAt = time.Now()
	go func() {
		st := fetchStatus(a.bin)
		a.refreshing.Store(false)
		_ = a.s.PostEvent(&statusEvent{t: time.Now(), st: st})
	}()
}

func (a *App) doStart() {
	a.async("iniciando el servicio…", func() error { return startServer(a.bin) }, "Servicio iniciado")
}

func (a *App) doStop() {
	a.async("deteniendo el servicio…", func() error { return stopServer(a.bin) }, "Servicio detenido")
}

func (a *App) doRestart() {
	a.async("reiniciando el servicio…", func() error {
		_ = stopServer(a.bin)
		time.Sleep(time.Second)
		return startServer(a.bin)
	}, "Servicio reiniciado")
}

func (a *App) doAutostart() {
	if a.st.installed {
		a.confirm("Desinstalar arranque automático",
			"Se detendrá el servicio y se eliminará el LaunchAgent: tras reiniciar, RustDesk no volverá a arrancar solo. ¿Continuar?",
			func() {
				a.async("desinstalando el arranque automático…", func() error { return uninstallAgent(a.bin) },
					"Arranque automático desinstalado")
			})
		return
	}
	a.async("instalando el arranque automático…", func() error { return installAgent(a.bin) },
		"Arranque automático instalado")
}

// euid se puede sustituir en las pruebas.
var euid = os.Geteuid

// osEuid conserva el valor real para restaurarlo tras las pruebas.
var osEuid = os.Geteuid

// needRoot avisa si falta root: la CLI de RustDesk lo exige para cambiar la configuración.
func (a *App) needRoot() bool {
	if euid() == 0 {
		return true
	}
	a.msgBox("Se necesita root",
		"La CLI de RustDesk exige privilegios de administrador para cambiar el servidor o la contraseña.\n\n"+
			"Salga y ejecute:  sudo mgremote\n\nTambién puede hacerlo desde la ventana de RustDesk.", true)
	return false
}

func (a *App) needRunning() bool {
	if a.st.running {
		return true
	}
	a.msgBox("Servicio detenido",
		"La configuración se aplica a través del servicio en marcha. Inícielo primero (F5).", true)
	return false
}

func (a *App) openServerForm() {
	if !a.needRoot() || !a.needRunning() {
		return
	}
	a.form = &form{
		title:  "Servidor propio de RustDesk",
		labels: []string{"Servidor (hbbs)", "Relay (hbbr)", "Clave pública"},
		vals:   [][]rune{nil, nil, nil},
		masked: []bool{false, false, false},
		hints: []string{
			"Relay vacío = mismo servidor que hbbs",
			"La clave es el contenido de id_ed25519.pub",
			"Los campos vacíos no se modifican",
		},
		onOK: func(v []string) string {
			srv, relay, key := strings.TrimSpace(v[0]), strings.TrimSpace(v[1]), strings.TrimSpace(v[2])
			if srv == "" && relay == "" && key == "" {
				return "Rellene al menos un campo"
			}
			a.async("aplicando el servidor…", func() error { return setConfig(a.bin, srv, relay, key) },
				"Servidor configurado")
			return ""
		},
	}
	a.openDlg(dlgForm)
}

func (a *App) openPasswordForm() {
	if !a.needRoot() || !a.needRunning() {
		return
	}
	a.form = &form{
		title:  "Contraseña permanente",
		labels: []string{"Nueva contraseña", "Repetir contraseña"},
		vals:   [][]rune{nil, nil},
		masked: []bool{true, true},
		hints: []string{
			"Mínimo 8 caracteres",
			"RustDesk la recibe como argumento: es visible un instante en «ps»",
		},
		onOK: func(v []string) string {
			if len([]rune(v[0])) < 8 {
				return "La contraseña debe tener al menos 8 caracteres"
			}
			if v[0] != v[1] {
				return "Las contraseñas no coinciden"
			}
			pw := v[0]
			a.async("cambiando la contraseña…", func() error { return setPassword(a.bin, pw) }, "Contraseña actualizada")
			return ""
		},
	}
	a.openDlg(dlgForm)
}

func (a *App) reloadLog() {
	a.log = strings.Split(strings.TrimRight(tailLog(400), "\n"), "\n")
	a.logAt = time.Now()
}

func (a *App) tick() {
	now := time.Now()
	if now.Sub(a.logAt) >= 2*time.Second {
		a.reloadLog()
	}
	if a.busy == "" && now.Sub(a.stAt) >= 3*time.Second {
		a.refreshAsync()
	}
}

// ---- Distribución y dibujo ----

func (a *App) layout() {
	a.W, a.H = a.s.Size()
	a.buildMenus()
	dy, dh := 1, a.H-2
	topH := 12
	if dh-topH < 6 {
		topH = max(8, dh-6)
	}
	aw := 38
	if a.W < 90 {
		aw = 34
	}
	a.wins[wActions].r = rect{0, dy, aw, topH}
	a.wins[wStatus].r = rect{aw, dy, a.W - aw, topH}
	a.wins[wLog].r = rect{0, dy + topH, a.W, dh - topH}
}

func (a *App) draw() {
	a.s.Clear()
	c := &canvas{a.s, rect{0, 0, a.W, a.H}}
	c.fill(rect{0, 0, a.W, a.H}, '░', stDesktop)
	if a.W < 60 || a.H < 20 {
		c.str(1, a.H/2, "Terminal demasiado pequeña (mín. 60x20)", stMenu)
		a.s.Show()
		return
	}
	for i := range a.wins {
		if winID(i) != a.focus {
			a.drawWindow(c, a.wins[i])
		}
	}
	a.drawWindow(c, a.wins[a.focus])
	a.drawMenuBar(c)
	a.drawStatus(c)
	if a.menuOpen {
		a.drawDropdown(c)
	}
	if a.dlg {
		a.drawDialog(c)
	}
	if a.dlg && a.dlgKind == dlgForm && a.form != nil && a.form.focus < len(a.form.vals) {
		a.s.ShowCursor(a.form.cx, a.form.cy)
	} else {
		a.s.HideCursor()
	}
	a.s.Show()
}

func (a *App) drawWindow(c *canvas, w *Win) {
	foc := a.focus == w.id
	fst := stFrame
	if foc {
		fst = stFrameAct
	}
	c.fill(w.r, ' ', stText)
	c.frame(w.r, fst, foc)
	title := w.title
	if w.id == wLog && a.logOff > 0 {
		title += fmt.Sprintf(" (↑%d)", a.logOff)
	}
	t := " " + title + " "
	tx := w.r.x + (w.r.w-len([]rune(t)))/2
	if foc {
		c.str(tx, w.r.y, t, stTitleAct)
	} else {
		c.str(tx, w.r.y, t, stFrame)
	}
	cc := c.sub(inner(w.r))
	switch w.id {
	case wActions:
		a.drawActions(cc, w)
	case wStatus:
		a.drawStatusWin(cc, w)
	case wLog:
		a.drawLog(cc, w)
	}
}

func (a *App) drawActions(c *canvas, w *Win) {
	in := inner(w.r)
	a.actHits = a.actHits[:0]
	for i, it := range a.actions() {
		y := in.y + i
		if it.sep {
			for x := in.x; x < in.x+in.w; x++ {
				c.put(x, y, '─', stGrid)
			}
			continue
		}
		st, hs := stText, sty(cYellow, cBlue)
		if i == a.sel {
			if a.focus == wActions {
				st, hs = stSel, sty(cRed, cCyan)
			} else {
				st, hs = stLabel, sty(cYellow, cBlue)
			}
			c.fill(rect{in.x, y, in.w, 1}, ' ', st)
		}
		c.hot(in.x+1, y, it.label, st, hs)
		if it.key != "" {
			c.str(in.x+in.w-1-len(it.key), y, it.key, st)
		}
		i := i
		a.actHits = append(a.actHits, hit{rect{in.x, y, in.w, 1}, func() {
			if a.sel == i && a.focus == wActions {
				a.runAction(i)
				return
			}
			a.sel, a.focus = i, wActions
		}})
	}
}

func (a *App) runAction(i int) {
	items := a.actions()
	if i >= 0 && i < len(items) && !items[i].sep && items[i].act != nil {
		items[i].act()
	}
}

func (a *App) selMove(d int) {
	items := a.actions()
	n := len(items)
	for k := 0; k < n; k++ {
		a.sel = (a.sel + d + n) % n
		if !items[a.sel].sep {
			return
		}
	}
}

func (a *App) kv(c *canvas, x, y int, k, v string, vs tcell.Style) {
	c.str(x, y, k, stLabel)
	c.strMax(x+11, y, c.clip.x+c.clip.w-(x+11), v, vs, false)
}

// kvp es como kv pero para rutas: si no caben, se recorta el principio (lo útil es el final).
func (a *App) kvp(c *canvas, x, y int, k, v string, vs tcell.Style) {
	c.str(x, y, k, stLabel)
	if w := c.clip.x + c.clip.w - (x + 11); w > 0 {
		c.str(x+11, y, truncLeft(v, w), vs)
	}
}

func (a *App) drawStatusWin(c *canvas, w *Win) {
	in := inner(w.r)
	x, y := in.x+1, in.y
	s := a.st
	if !a.have {
		c.str(x, y, "Leyendo estado…", stDim)
		return
	}
	bin, bst := a.bin, stOK
	if !s.binOK {
		bin, bst = "no encontrado: "+a.bin, stBad
	}
	a.kvp(c, x, y, "Binario", bin, bst)
	y++
	svc, sst := "○ detenido", stBad
	if s.running {
		svc, sst = "● en ejecución", stOK
		if len(s.pids) > 0 {
			svc += "  pid " + strings.Join(s.pids, ",")
		}
	}
	a.kv(c, x, y, "Servicio", svc, sst)
	y++
	arr, ast := "○ no instalado", stBad
	switch {
	case s.installed && s.running:
		arr, ast = "● LaunchAgent: "+s.agent, stOK
	case s.installed:
		arr, ast = "◐ LaunchAgent: "+s.agent, stWarn
	}
	a.kv(c, x, y, "Arranque", arr, ast)
	y++
	switch {
	case s.id != "":
		a.kv(c, x, y, "ID", s.id, stHdr)
	case s.idErr != "":
		a.kv(c, x, y, "ID", s.idErr, stWarn)
	default:
		a.kv(c, x, y, "ID", "—", stDim)
	}
	y += 2
	u := targetUser()
	root := "no"
	if s.isRoot {
		root = "sí"
	}
	a.kv(c, x, y, "Usuario", fmt.Sprintf("uid %d · root: %s", u.uid, root), stText)
	y++
	a.kvp(c, x, y, "Agente", plistPath(), stDim)
	y++
	a.kvp(c, x, y, "Registro", logPath(), stDim)
	y++
	if a.busy != "" {
		c.strMax(x, in.y+in.h-1, in.w-2, "⏳ "+a.busy, stWarn.Bold(true), false)
	}
}

func (a *App) drawLog(c *canvas, w *Win) {
	in := inner(w.r)
	if len(a.log) == 0 || (len(a.log) == 1 && a.log[0] == "") {
		c.str(in.x+1, in.y, "(registro vacío)", stDim)
		return
	}
	vis := in.h
	maxOff := max(0, len(a.log)-vis)
	a.logOff = clamp(a.logOff, 0, maxOff)
	end := len(a.log) - a.logOff
	start := max(0, end-vis)
	for i := start; i < end; i++ {
		ln := a.log[i]
		st := stText
		low := strings.ToLower(ln)
		switch {
		case strings.Contains(low, "error") || strings.Contains(low, "fatal") || strings.Contains(low, "panic"):
			st = stBad
		case strings.Contains(low, "warn"):
			st = stWarn
		case strings.HasPrefix(ln, "INFO"):
			st = stDim
		}
		c.strMax(in.x+1, in.y+i-start, in.w-2, ln, st, false)
	}
}

func (a *App) drawMenuBar(c *canvas) {
	c.fill(rect{0, 0, a.W, 1}, ' ', stMenu)
	a.menuX = a.menuX[:0]
	x := 1
	for i, m := range a.menus {
		w := hotLen(m.title) + 2
		a.menuX = append(a.menuX, x)
		if a.menuOpen && i == a.menuIdx {
			c.fill(rect{x, 0, w, 1}, ' ', stMenuSel)
			c.hot(x+1, 0, m.title, stMenuSel, stMenuSelH)
		} else {
			c.hot(x+1, 0, m.title, stMenu, stMenuHot)
		}
		x += w
	}
	title := "mgremote"
	c.str(a.W-9, 0, time.Now().Format("15:04:05"), stMenu)
	c.str(a.W-12-len([]rune(title)), 0, title, stMenu)
}

func (a *App) drawStatus(c *canvas) {
	y := a.H - 1
	c.fill(rect{0, y, a.W, 1}, ' ', stMenu)
	a.statusHits = a.statusHits[:0]
	items := []struct {
		l string
		f func()
	}{
		{"~F1~ Ayuda", func() { a.openDlg(dlgAbout) }},
		{"~F2~ Tema", a.nextTheme},
		{"~F5~ Iniciar", a.doStart},
		{"~F6~ Detener", a.doStop},
		{"~F7~ Servidor", a.openServerForm},
		{"~F8~ Clave", a.openPasswordForm},
		{"~F10~ Menú", func() { a.openMenu(0) }},
		{"~Alt-X~ Salir", func() { a.quit = true }},
	}
	x := 1
	for _, it := range items {
		w := hotLen(it.l)
		if x+w+2 >= a.W {
			break
		}
		c.hot(x, y, it.l, stMenu, stMenuHot)
		a.statusHits = append(a.statusHits, hit{rect{x, y, w, 1}, it.f})
		x += w + 2
	}
	if a.flash != "" && time.Now().Before(a.flashUntil) {
		c.fill(rect{0, y, a.W, 1}, ' ', stMenu) // el mensaje ocupa toda la barra
		a.statusHits = a.statusHits[:0]
		st := sty(cBlack, cLGray).Bold(true)
		if a.flashErr {
			st = sty(cRed, cLGray).Bold(true)
		}
		c.strMax(1, y, a.W-2, a.flash, st, false)
		return
	}
	ind, st := "● leyendo", sty(cDGray, cLGray)
	if a.have {
		switch {
		case a.st.running:
			ind, st = "● servicio activo", sty(cGreen, cLGray)
		default:
			ind, st = "● servicio detenido", sty(cRed, cLGray)
		}
	}
	if x+len([]rune(ind))+2 < a.W {
		c.str(a.W-len([]rune(ind))-1, y, ind, st)
	}
}

func (a *App) drawDropdown(c *canvas) {
	m := a.menus[a.menuIdx]
	w := 0
	for _, it := range m.items {
		w = max(w, hotLen(it.label)+len(it.key)+3)
	}
	w += 4
	r := rect{a.menuX[a.menuIdx], 1, w, len(m.items) + 2}
	if r.x+r.w > a.W {
		r.x = a.W - r.w
	}
	a.dropR = r
	c.fill(r, ' ', stMenu)
	c.frame(r, stMenu, false)
	for i, it := range m.items {
		y := r.y + 1 + i
		if it.sep {
			c.put(r.x, y, '├', stMenu)
			c.put(r.x+r.w-1, y, '┤', stMenu)
			for x := r.x + 1; x < r.x+r.w-1; x++ {
				c.put(x, y, '─', stMenu)
			}
			continue
		}
		st, hs := stMenu, stMenuHot
		if i == a.itemIdx {
			st, hs = stMenuSel, stMenuSelH
			c.fill(rect{r.x + 1, y, r.w - 2, 1}, ' ', stMenuSel)
		}
		c.hot(r.x+2, y, it.label, st, hs)
		c.str(r.x+r.w-2-len(it.key), y, it.key, st)
	}
	c.shadow(r)
}

// ---- Entrada ----

func (a *App) handle(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventResize:
		a.s.Sync()
	case *tcell.EventKey:
		a.onKey(e)
	case *tcell.EventMouse:
		a.onMouse(e)
	case *statusEvent:
		a.st, a.have = e.st, true
	case *doneEvent:
		a.busy = ""
		if e.err != nil {
			a.msgBox("Error", e.err.Error(), true)
		} else {
			a.setFlash(e.ok, false)
		}
		time.AfterFunc(1200*time.Millisecond, a.refreshAsync)
	}
}

func (a *App) openMenu(i int) { a.menuOpen, a.menuIdx, a.itemIdx = true, i, 0; a.skipSep(1) }

func (a *App) skipSep(d int) {
	items := a.menus[a.menuIdx].items
	for i := 0; i < len(items) && items[a.itemIdx].sep; i++ {
		a.itemIdx = (a.itemIdx + d + len(items)) % len(items)
	}
}

func (a *App) runItem() {
	it := a.menus[a.menuIdx].items[a.itemIdx]
	a.menuOpen = false
	if it.act != nil {
		it.act()
	}
}

func (a *App) scrollLog(d int) { a.logOff = max(0, a.logOff+d) }

func (a *App) onKey(e *tcell.EventKey) {
	if a.dlg {
		a.dlgKey(e)
		return
	}
	if a.menuOpen {
		n := len(a.menus[a.menuIdx].items)
		switch e.Key() {
		case tcell.KeyEsc, tcell.KeyF10:
			a.menuOpen = false
		case tcell.KeyLeft:
			a.openMenu((a.menuIdx + len(a.menus) - 1) % len(a.menus))
		case tcell.KeyRight:
			a.openMenu((a.menuIdx + 1) % len(a.menus))
		case tcell.KeyUp:
			a.itemIdx = (a.itemIdx + n - 1) % n
			a.skipSep(-1)
		case tcell.KeyDown:
			a.itemIdx = (a.itemIdx + 1) % n
			a.skipSep(1)
		case tcell.KeyEnter:
			a.runItem()
		case tcell.KeyRune:
			for i, it := range a.menus[a.menuIdx].items {
				if !it.sep && hotKey(it.label) == lower(e.Rune()) {
					a.itemIdx = i
					a.runItem()
					break
				}
			}
		}
		return
	}
	alt := e.Modifiers()&tcell.ModAlt != 0
	switch e.Key() {
	case tcell.KeyCtrlC:
		a.quit = true
	case tcell.KeyF1:
		a.openDlg(dlgAbout)
	case tcell.KeyF2:
		a.nextTheme()
	case tcell.KeyF3:
		a.refreshAsync()
	case tcell.KeyF4:
		a.doAutostart()
	case tcell.KeyF5:
		a.doStart()
	case tcell.KeyF6:
		a.doStop()
	case tcell.KeyF7:
		a.openServerForm()
	case tcell.KeyF8:
		a.openPasswordForm()
	case tcell.KeyF10:
		a.openMenu(0)
	case tcell.KeyTab, tcell.KeyBacktab:
		if a.focus == wActions {
			a.focus = wLog
		} else {
			a.focus = wActions
		}
	case tcell.KeyUp:
		a.moveKey(-1)
	case tcell.KeyDown:
		a.moveKey(1)
	case tcell.KeyPgUp:
		a.scrollLog(10)
	case tcell.KeyPgDn:
		a.scrollLog(-10)
	case tcell.KeyHome:
		if a.focus == wLog {
			a.scrollLog(1 << 20)
		} else {
			a.sel = 0
		}
	case tcell.KeyEnd:
		if a.focus == wLog {
			a.logOff = 0
		} else {
			a.sel = len(a.actions()) - 1
		}
	case tcell.KeyEnter:
		if a.focus == wActions {
			a.runAction(a.sel)
		}
	case tcell.KeyRune:
		r := lower(e.Rune())
		if alt {
			if r == 'x' {
				a.quit = true
				return
			}
			for i, m := range a.menus {
				if hotKey(m.title) == r {
					a.openMenu(i)
					return
				}
			}
			return
		}
		switch r {
		case 'q':
			a.quit = true
			return
		case 't':
			a.nextTheme()
			return
		}
		// Atajos de letra: los mismos que las teclas rápidas del menú Servicio.
		for i, it := range a.actions() {
			if !it.sep && hotKey(it.label) == r {
				a.sel = i
				a.runAction(i)
				return
			}
		}
	}
}

func (a *App) moveKey(d int) {
	if a.focus == wLog {
		a.scrollLog(-d)
		return
	}
	a.selMove(d)
}

func (a *App) onMouse(e *tcell.EventMouse) {
	x, y := e.Position()
	btn := e.Buttons()
	press := btn&tcell.Button1 != 0 && a.prevBtn&tcell.Button1 == 0
	a.prevBtn = btn
	wheel := 0
	if btn&tcell.WheelUp != 0 {
		wheel = -1
	}
	if btn&tcell.WheelDown != 0 {
		wheel = 1
	}
	if wheel != 0 && !a.dlg && !a.menuOpen {
		if a.wins[wLog].r.contains(x, y) {
			a.scrollLog(-3 * wheel)
		} else if a.wins[wActions].r.contains(x, y) {
			a.selMove(wheel)
		}
		return
	}
	if !press {
		return
	}
	if a.dlg {
		if a.dlgKind == dlgForm && a.form != nil {
			for i, r := range a.form.rects {
				if r.contains(x, y) {
					a.form.focus = i
					return
				}
			}
		}
		for _, h := range append([]hit{}, a.dlgBtns...) {
			if h.r.contains(x, y) {
				h.act()
				break
			}
		}
		return
	}
	if a.menuOpen {
		if a.dropR.contains(x, y) {
			i := y - a.dropR.y - 1
			items := a.menus[a.menuIdx].items
			if i >= 0 && i < len(items) && !items[i].sep {
				a.itemIdx = i
				a.runItem()
			}
			return
		}
		a.menuOpen = false
		if y != 0 {
			return
		}
	}
	if y == 0 {
		for i, m := range a.menus {
			if x >= a.menuX[i] && x < a.menuX[i]+hotLen(m.title)+2 {
				a.openMenu(i)
				return
			}
		}
		return
	}
	if y == a.H-1 {
		for _, h := range a.statusHits {
			if h.r.contains(x, y) {
				h.act()
				return
			}
		}
		return
	}
	for _, h := range a.actHits {
		if h.r.contains(x, y) {
			h.act()
			return
		}
	}
	if a.wins[wLog].r.contains(x, y) {
		a.focus = wLog
	} else if a.wins[wActions].r.contains(x, y) {
		a.focus = wActions
	}
}

// ---- Bucle principal ----

func (a *App) run() {
	evCh := make(chan tcell.Event, 16)
	go func() {
		for {
			ev := a.s.PollEvent()
			if ev == nil {
				close(evCh)
				return
			}
			evCh <- ev
		}
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	a.reloadLog()
	a.refreshAsync()
	a.layout()
	a.draw()
	for !a.quit {
		select {
		case ev, ok := <-evCh:
			if !ok {
				return
			}
			a.handle(ev)
		case <-tick.C:
			a.tick()
		}
		a.layout()
		a.draw()
	}
}

// ---- Utilidades ----

func lower(r rune) rune { return []rune(strings.ToLower(string(r)))[0] }

func clamp(v, lo, hi int) int { return max(lo, min(hi, v)) }

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[:max(n, 0)])
	}
	return string(r[:n-1]) + "…"
}

func truncLeft(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	if n <= 1 {
		return string(r[len(r):])
	}
	return "…" + string(r[len(r)-(n-1):])
}
