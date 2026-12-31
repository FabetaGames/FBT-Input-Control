//go:build !windows

package main

import (
	"errors"
	"fmt"
	"os"
)

func startCapture(*Hub) error {
	return errors.New("a captura real só funciona no Windows; use -demo")
}
func openBrowser(string)                            {}
func alreadyRunning() bool                          { return false }
func showError(s string)                            { fmt.Fprintln(os.Stderr, s) }
func runTray(_ *Hub, panel string, a func() string) { fmt.Println(panel, a()); select {} }
