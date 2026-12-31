// FBT Input Control: mostra teclado, mouse e controle do PC de jogos no OBS de outro PC.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"
)

const appName = "FBT Input Control"

func fail(format string, a ...any) {
	showError(fmt.Sprintf(format, a...))
	os.Exit(1)
}

func main() {
	port := flag.Int("port", 0, "porta (fica salva)")
	demo := flag.Bool("demo", false, "simula entradas em vez de capturar")
	noBrowser := flag.Bool("nobrowser", false, "não abre o painel na primeira vez")
	flag.Parse()

	path := configPath()
	cfg, first := loadConfig(path)
	if *port != 0 {
		cfg.Port = *port
		cfg = cfg.sane()
	}
	panel := fmt.Sprintf("http://127.0.0.1:%d/", cfg.Port)
	if alreadyRunning() { // abrir de novo = mostrar o painel do que já está rodando
		openBrowser(panel)
		return
	}
	ln, err := net.Listen("tcp4", fmt.Sprintf("0.0.0.0:%d", cfg.Port))
	if err != nil {
		fail("Não consegui abrir a porta %d: outro programa está usando.\n\nSe o InputLink antigo estiver aberto, feche-o. Se não, abra este programa com a opção -port 7400.\n\n(%v)", cfg.Port, err)
	}
	if err := saveConfig(path, cfg); err != nil {
		showError("Não consegui salvar a configuração: " + err.Error())
	}

	hub := newHub(cfg)
	if *demo {
		go runDemo(hub)
	} else if err := startCapture(hub); err != nil {
		fail("%v", err)
	}
	server := newServer(hub, path)
	if !*demo {
		go server.rememberPad()
	}
	srv := &http.Server{Handler: server.Handler(), ReadHeaderTimeout: 5 * time.Second}
	go func() { fail("O servidor parou: %v", srv.Serve(ln)) }()

	if first && !*noBrowser {
		openBrowser(panel)
	}
	runTray(hub, panel, func() string {
		if ips := lanIPs(); len(ips) > 0 {
			c := hub.Config()
			return fmt.Sprintf("http://%s:%d/o/%s", ips[0], c.Port, c.Token)
		}
		return ""
	})
}
