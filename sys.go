// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	label = "com.rdctl.rustdesk"
	// Con el nombre anterior del proyecto (mgremote): agente de usuario y, antes, un agente
	// instalado como root con el build de Flutter.
	oldName     = "mgremote"
	oldLabel    = "com.mgremote.rustdesk"
	legacyPlist = "/Library/LaunchAgents/" + oldLabel + ".plist"
)

type status struct {
	binOK     bool
	isRoot    bool
	running   bool
	pids      []string
	installed bool
	agent     string // estado de launchd, p.ej. "running" o "spawn scheduled (salida 78)"
	id        string
	idErr     string
}

// defaultBinPath devuelve el binario de RustDesk instalado. El build Sciter se llama
// "rustdesk" y el oficial "RustDesk"; APFS no distingue mayúsculas, así que sirven ambos.
func defaultBinPath() string {
	return "/Applications/RustDesk.app/Contents/MacOS/rustdesk"
}

type usr struct {
	uid, gid int
	home     string
}

// targetUser es el usuario de la sesión gráfica: con sudo, el que lo invocó. El instalador
// (.pkg) corre como root sin SUDO_USER y le indica el usuario con RDCTL_USER.
func targetUser() usr {
	u := usr{uid: os.Getuid(), gid: os.Getgid()}
	u.home, _ = os.UserHomeDir()
	if os.Geteuid() == 0 {
		name := firstNonEmpty(os.Getenv("RDCTL_USER"), os.Getenv("MGREMOTE_USER"), os.Getenv("SUDO_USER"))
		if name != "" && name != "root" {
			if cu, err := user.Lookup(name); err == nil {
				u.uid, _ = strconv.Atoi(cu.Uid)
				u.gid, _ = strconv.Atoi(cu.Gid)
				u.home = cu.HomeDir
			}
		}
	}
	return u
}

func plistPath() string {
	return filepath.Join(targetUser().home, "Library", "LaunchAgents", label+".plist")
}

func logPath() string {
	return filepath.Join(targetUser().home, "Library", "Logs", "rdctl-rustdesk.log")
}

func agentDomain() string { return fmt.Sprintf("gui/%d", targetUser().uid) }
func agentTarget() string { return agentDomain() + "/" + label }

// run ejecuta un comando con timeout y devuelve stdout+stderr combinados.
func run(timeout time.Duration, name string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	// Si un proceso nieto hereda las tuberías, Wait no debe quedarse colgado.
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	out := strings.TrimSpace(buf.String())
	if ctx.Err() == context.DeadlineExceeded {
		return out, errors.New("tiempo de espera agotado")
	}
	return out, err
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func serverPattern(bin string) string {
	return regexp.QuoteMeta(bin) + " --server"
}

var (
	reState = regexp.MustCompile(`(?m)^\s*state = (.+)$`)
	reExit  = regexp.MustCompile(`(?m)^\s*last exit code = (.+)$`)
)

// parseAgent resume la salida de `launchctl print`.
func parseAgent(out string) string {
	st := "cargado"
	if m := reState.FindStringSubmatch(out); m != nil {
		st = strings.TrimSpace(m[1])
	}
	if m := reExit.FindStringSubmatch(out); m != nil {
		code := strings.TrimSpace(m[1])
		if !strings.HasPrefix(code, "(never") && !strings.HasPrefix(code, "0") {
			st += " (salida " + code + ")"
		}
	}
	return st
}

// agentState resume lo que dice launchd del agente, o "" si no está cargado.
func agentState() string {
	out, err := run(5*time.Second, "launchctl", "print", agentTarget())
	if err != nil {
		return ""
	}
	return parseAgent(out)
}

// isRunning dice si hay un `rustdesk --server` en marcha.
func isRunning(bin string) bool {
	out, _ := run(3*time.Second, "pgrep", "-if", serverPattern(bin))
	return len(strings.Fields(out)) > 0
}

func fetchStatus(bin string) status {
	s := status{isRoot: os.Geteuid() == 0}
	if _, err := os.Stat(bin); err == nil {
		s.binOK = true
	}
	if _, err := os.Stat(plistPath()); err == nil {
		s.installed = true
		s.agent = agentState()
		if s.agent == "" {
			s.agent = "descargado"
		}
	}
	out, _ := run(3*time.Second, "pgrep", "-if", serverPattern(bin))
	s.pids = strings.Fields(out)
	s.running = len(s.pids) > 0
	// --get-id habla con el servicio por IPC: sin servicio se queda esperando.
	if s.binOK && s.running {
		out, err := run(5*time.Second, bin, "--get-id")
		if err != nil || out == "" {
			s.idErr = lastLine(out)
			if s.idErr == "" && err != nil {
				s.idErr = err.Error()
			}
		} else {
			s.id = lastLine(out)
		}
	}
	return s
}

// chownUser deja un fichero creado como root a nombre del usuario real.
func chownUser(path string) {
	if os.Geteuid() == 0 {
		u := targetUser()
		_ = os.Chown(path, u.uid, u.gid)
	}
}

func ensureDir(dir string) error {
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	chownUser(dir)
	return nil
}

func killServers(bin string) {
	// pkill devuelve 1 si no había procesos: no es un error para nosotros.
	_, _ = run(5*time.Second, "pkill", "-if", serverPattern(bin))
}

func installAgent(bin string) error {
	if _, err := os.Stat(bin); err != nil {
		return fmt.Errorf("no existe %s", bin)
	}
	if err := migrateOld(); err != nil {
		return err
	}
	pp, lp := plistPath(), logPath()
	for _, d := range []string{filepath.Dir(pp), filepath.Dir(lp)} {
		if err := ensureDir(d); err != nil {
			return err
		}
	}
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key><string>%s</string>
	<key>ProgramArguments</key>
	<array><string>%s</string><string>--server</string></array>
	<key>RunAtLoad</key><true/>
	<key>KeepAlive</key><true/>
	<key>ThrottleInterval</key><integer>15</integer>
	<key>ProcessType</key><string>Interactive</string>
	<key>StandardOutPath</key><string>%s</string>
	<key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, label, bin, lp, lp)
	if err := os.WriteFile(pp, []byte(plist), 0o644); err != nil {
		return err
	}
	chownUser(pp)
	// Recarga limpia: sin esto, bootstrap falla si el agente ya estaba cargado.
	_, _ = run(10*time.Second, "launchctl", "bootout", agentTarget())
	killServers(bin)
	if out, err := run(10*time.Second, "launchctl", "bootstrap", agentDomain(), pp); err != nil {
		return fmt.Errorf("launchctl bootstrap: %s (¿hay una sesión gráfica iniciada?)", firstNonEmpty(lastLine(out), err.Error()))
	}
	return nil
}

// migrateOld descarga y borra lo que dejó el proyecto con su nombre anterior (mgremote):
// el agente de usuario, el agente de root de la versión con Flutter y el registro viejo.
func migrateOld() error {
	home := targetUser().home
	_, _ = run(10*time.Second, "launchctl", "bootout", agentDomain()+"/"+oldLabel)
	for _, p := range []string{
		filepath.Join(home, "Library", "LaunchAgents", oldLabel+".plist"),
		filepath.Join(home, "Library", "Logs", oldName+"-rustdesk.log"),
	} {
		_ = os.Remove(p)
	}
	if _, err := os.Stat(legacyPlist); err == nil {
		if err := os.Remove(legacyPlist); err != nil {
			return fmt.Errorf("hay un agente antiguo: ejecuta  sudo rm %s", legacyPlist)
		}
	}
	return nil
}

func startServer(bin string) error {
	if _, err := os.Stat(plistPath()); err != nil {
		return installAgent(bin)
	}
	// Si ya estaba cargado, bootstrap falla y se ignora.
	_, _ = run(10*time.Second, "launchctl", "bootstrap", agentDomain(), plistPath())
	if out, err := run(10*time.Second, "launchctl", "kickstart", "-k", agentTarget()); err != nil {
		return fmt.Errorf("launchctl kickstart: %s", firstNonEmpty(lastLine(out), err.Error()))
	}
	return nil
}

func stopServer(bin string) error {
	// bootout descarga el agente: con KeepAlive, matar el proceso a secas lo relanzaría.
	_, _ = run(10*time.Second, "launchctl", "bootout", agentTarget())
	killServers(bin)
	return nil
}

func uninstallAgent(bin string) error {
	_ = stopServer(bin)
	if err := os.Remove(plistPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func setOption(bin, name, value string) error {
	out, err := run(10*time.Second, bin, "--option", name, value)
	if err != nil {
		return fmt.Errorf("%s: %s", name, firstNonEmpty(lastLine(out), err.Error()))
	}
	return nil
}

func setConfig(bin, rendezvous, relay, key string) error {
	if rendezvous != "" && relay == "" {
		relay = rendezvous
	}
	var errs []string
	for _, o := range [][2]string{
		{"custom-rendezvous-server", rendezvous},
		{"relay-server", relay},
		{"key", key},
	} {
		if o[1] == "" {
			continue
		}
		if err := setOption(bin, o[0], o[1]); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(errs) > 0 {
		return errors.New(strings.Join(errs, "; "))
	}
	return nil
}

func setPassword(bin, pw string) error {
	out, err := run(10*time.Second, bin, "--password", pw)
	if err != nil {
		return fmt.Errorf("%s", firstNonEmpty(lastLine(out), err.Error()))
	}
	return nil
}

// tailLog devuelve las últimas n líneas del registro.
func tailLog(n int) string {
	data, err := os.ReadFile(logPath())
	if err != nil {
		return "(sin registro: " + err.Error() + ")"
	}
	if len(data) > 32*1024 {
		data = data[len(data)-32*1024:]
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
