// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"
)

const cliUsage = `Uso: mgremote [comando] [opciones]

Sin comando abre la interfaz de texto. Comandos:

  status           muestra el estado (sale con 1 si el servicio está detenido)
  start | stop | restart
  install-agent    instala el arranque automático (LaunchAgent del usuario)
  uninstall-agent  lo elimina y detiene el servicio
  configure        aplica --server/--relay/--key (requiere sudo y servicio en marcha)
  set-password     cambia la contraseña permanente (requiere sudo y servicio en marcha)
  setup            todo de una vez: instala el agente, configura y pide la contraseña
  version

Opciones:
  --bin RUTA           ejecutable de RustDesk
  --server HOST        servidor hbbs (ID/rendezvous)
  --relay HOST         servidor hbbr (por defecto, el mismo)
  --key CLAVE          clave pública (id_ed25519.pub)
  --password-stdin     lee la contraseña de la entrada estándar (sin preguntar)
  --no-password        en «setup», no tocar la contraseña

Ejemplo:
  sudo mgremote setup --server mi.dominio.com --key AbC...=
`

// isCommand dice si el primer argumento es un subcomando y no una opción.
func isCommand(args []string) bool {
	return len(args) > 0 && !strings.HasPrefix(args[0], "-")
}

// checkPassword aplica la política mínima de contraseñas.
func checkPassword(p string) error {
	if len([]rune(p)) < 8 {
		return errors.New("la contraseña debe tener al menos 8 caracteres")
	}
	return nil
}

func readPassword(fromStdin bool) (string, error) {
	if fromStdin {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", errors.New("no se pudo leer la contraseña de la entrada estándar")
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("sin terminal: use --password-stdin")
	}
	fmt.Fprint(os.Stderr, "Nueva contraseña: ")
	p1, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	fmt.Fprint(os.Stderr, "Repetir contraseña: ")
	p2, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	if err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("las contraseñas no coinciden")
	}
	return string(p1), nil
}

func waitRunning(bin string, timeout time.Duration) bool {
	end := time.Now().Add(timeout)
	for time.Now().Before(end) {
		if isRunning(bin) {
			return true
		}
		time.Sleep(500 * time.Millisecond)
	}
	return false
}

func needRootCLI() error {
	if euid() != 0 {
		return errors.New("esta operación necesita root: ejecute con sudo")
	}
	return nil
}

// runCLI ejecuta un subcomando y devuelve el código de salida.
func runCLI(args []string) int {
	cmd := args[0]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	bin := fs.String("bin", firstNonEmpty(os.Getenv("RUSTDESK_BIN"), defaultBinPath()), "")
	server := fs.String("server", "", "")
	relay := fs.String("relay", "", "")
	key := fs.String("key", "", "")
	pwStdin := fs.Bool("password-stdin", false, "")
	noPw := fs.Bool("no-password", false, "")
	fs.Usage = func() { fmt.Fprint(os.Stderr, cliUsage) }
	if cmd == "help" || cmd == "-h" {
		fmt.Print(cliUsage)
		return 0
	}
	if cmd == "version" {
		fmt.Println("mgremote", version)
		return 0
	}
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintln(os.Stderr, "mgremote:", err)
		return 1
	}
	switch cmd {
	case "status":
		s := fetchStatus(*bin)
		fmt.Printf("binario:   %v (%s)\nservicio:  %s\narranque:  %s\nid:        %s\n",
			s.binOK, *bin, map[bool]string{true: "en ejecución", false: "detenido"}[s.running],
			firstNonEmpty(s.agent, "no instalado"), firstNonEmpty(s.id, "-"))
		if s.running {
			return 0
		}
		return 1
	case "start":
		if err := startServer(*bin); err != nil {
			return fail(err)
		}
		fmt.Println("servicio iniciado")
	case "stop":
		_ = stopServer(*bin)
		fmt.Println("servicio detenido")
	case "restart":
		_ = stopServer(*bin)
		time.Sleep(time.Second)
		if err := startServer(*bin); err != nil {
			return fail(err)
		}
		fmt.Println("servicio reiniciado")
	case "install-agent":
		return installAgentCLI(*bin)
	case "uninstall-agent":
		if err := uninstallAgent(*bin); err != nil {
			return fail(err)
		}
		fmt.Println("arranque automático desinstalado")
	case "configure":
		if err := needRootCLI(); err != nil {
			return fail(err)
		}
		if *server == "" && *relay == "" && *key == "" {
			return fail(errors.New("indique --server, --relay o --key"))
		}
		if !isRunning(*bin) {
			return fail(errors.New("el servicio no está en marcha: ejecute «mgremote start»"))
		}
		if err := setConfig(*bin, *server, *relay, *key); err != nil {
			return fail(err)
		}
		fmt.Println("servidor configurado")
	case "set-password":
		if err := needRootCLI(); err != nil {
			return fail(err)
		}
		if !isRunning(*bin) {
			return fail(errors.New("el servicio no está en marcha: ejecute «mgremote start»"))
		}
		return applyPassword(*bin, *pwStdin)
	case "setup":
		return setup(*bin, *server, *relay, *key, *pwStdin, *noPw)
	default:
		fmt.Fprintf(os.Stderr, "mgremote: comando desconocido %q\n\n%s", cmd, cliUsage)
		return 2
	}
	return 0
}

func applyPassword(bin string, fromStdin bool) int {
	pw, err := readPassword(fromStdin)
	if err == nil {
		err = checkPassword(pw)
	}
	if err == nil {
		err = setPassword(bin, pw)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "mgremote:", err)
		return 1
	}
	fmt.Println("contraseña actualizada")
	return 0
}

// installAgentCLI instala el agente. Si launchd no puede cargarlo todavía (por ejemplo, no hay
// sesión gráfica durante la instalación del .pkg), el fichero queda escrito y se cargará solo
// en el próximo inicio de sesión: no es un fallo.
func installAgentCLI(bin string) int {
	err := installAgent(bin)
	if err == nil {
		fmt.Println("arranque automático instalado")
		return 0
	}
	if _, statErr := os.Stat(plistPath()); statErr == nil {
		fmt.Printf("arranque automático instalado; se cargará en el próximo inicio de sesión (%v)\n", err)
		return 0
	}
	fmt.Fprintln(os.Stderr, "mgremote:", err)
	return 1
}

func setup(bin, server, relay, key string, pwStdin, noPw bool) int {
	if err := needRootCLI(); err != nil {
		fmt.Fprintln(os.Stderr, "mgremote:", err)
		return 1
	}
	if _, err := os.Stat(bin); err != nil {
		fmt.Fprintln(os.Stderr, "mgremote: no existe", bin)
		return 1
	}
	fmt.Println("• Instalando el arranque automático…")
	if code := installAgentCLI(bin); code != 0 {
		return code
	}
	fmt.Println("• Esperando a que arranque el servicio…")
	if !waitRunning(bin, 25*time.Second) {
		fmt.Fprintln(os.Stderr, "mgremote: el servicio no arrancó. ¿Hay una sesión gráfica iniciada? "+
			"Compruebe «mgremote status» y el registro", logPath())
		return 1
	}
	time.Sleep(2 * time.Second) // el IPC tarda un instante en estar disponible
	if server != "" || relay != "" || key != "" {
		fmt.Println("• Configurando el servidor…")
		if err := setConfig(bin, server, relay, key); err != nil {
			fmt.Fprintln(os.Stderr, "mgremote:", err)
			return 1
		}
	}
	if !noPw {
		fmt.Println("• Contraseña permanente")
		if code := applyPassword(bin, pwStdin); code != 0 {
			return code
		}
	}
	fmt.Println("\nListo. Conceda a RustDesk los permisos de Accesibilidad, Monitorización de entrada")
	fmt.Println("y Grabación de pantalla en Ajustes del Sistema → Privacidad y seguridad.")
	fmt.Println("Ejecute «mgremote status» o «sudo mgremote» para ver el estado.")
	return 0
}
