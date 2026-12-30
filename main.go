// Copyright (C) 2026 Miguel Gonzalez Oreiro <mgoreiro@gmail.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/gdamore/tcell/v2"
)

func main() {
	if isCommand(os.Args[1:]) {
		os.Exit(runCLI(os.Args[1:]))
	}
	bin := flag.String("bin", firstNonEmpty(os.Getenv("RUSTDESK_BIN"), defaultBinPath()), "ruta del ejecutable de RustDesk")
	themeName := flag.String("theme", firstNonEmpty(os.Getenv("RDCTL_THEME"), os.Getenv("MGREMOTE_THEME")), "tema de colores (por defecto auto): auto, turbo, xterm256, ansi, ambar, verde, oscuro")
	listThemes := flag.Bool("list-themes", false, "lista los temas y sale")
	showVer := flag.Bool("version", false, "muestra la versión")
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Uso: rdctl [opciones]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVer {
		fmt.Println("rdctl", version, runtime.GOOS+"/"+runtime.GOARCH)
		return
	}
	if *listThemes {
		fmt.Println("auto      según los colores del terminal")
		for _, t := range themes {
			fmt.Printf("%-9s %s\n", t.name, t.label)
		}
		fmt.Println("\nColores propios: ", cfgPath())
		return
	}

	s, err := tcell.NewScreen()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := s.Init(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	s.EnableMouse()
	s.SetTitle("rdctl")
	guard(s, func() {
		newApp(s, *bin, *themeName).run()
	})
	s.Fini()
}

// guard ejecuta la interfaz y, si hay un pánico, restaura el terminal antes de informar del error
// (si no, la pantalla quedaría en blanco y sin traza) y guarda la traza en un fichero.
func guard(s tcell.Screen, f func()) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		s.Fini()
		msg := fmt.Sprintf("rdctl %s (%s/%s): error interno: %v\n\n%s", version, runtime.GOOS, runtime.GOARCH, r, debug.Stack())
		fmt.Fprintln(os.Stderr, msg)
		if d, err := os.UserCacheDir(); err == nil {
			p := filepath.Join(d, "rdctl", "crash.log")
			if os.MkdirAll(filepath.Dir(p), 0o700) == nil && os.WriteFile(p, []byte(msg), 0o600) == nil {
				fmt.Fprintln(os.Stderr, "Traza guardada en", p)
			}
		}
		os.Exit(3)
	}()
	f()
}
