package main

import (
	"bytes"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed web
var webFS embed.FS

type Server struct {
	hub     *Hub
	path    string // config.json
	saveMu  sync.Mutex
	mu      sync.Mutex
	clients map[string]int // IPs com a animação aberta
}

func newServer(h *Hub, path string) *Server {
	return &Server{hub: h, path: path, clients: map[string]int{}}
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// local restringe o painel a este PC. Conferir também o Host barra sites que
// tentem alcançar o painel pelo navegador (DNS rebinding).
func local(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		host, _, err := net.SplitHostPort(r.Host)
		if err != nil {
			host = r.Host
		}
		if !isLoopback(ip) || !isLoopback(host) {
			http.Error(w, "O painel só abre no PC de jogos. No OBS use o endereço completo mostrado no painel.", http.StatusForbidden)
			return
		}
		// Exigir JSON impede que outro site envie formulários para cá.
		if r.Method == http.MethodPost && r.Header.Get("Content-Type") != "application/json" {
			http.Error(w, "json", http.StatusUnsupportedMediaType)
			return
		}
		f(w, r)
	}
}

func (s *Server) authed(f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.PathValue("token")), []byte(s.hub.Config().Token)) != 1 {
			http.Error(w, "Endereço inválido: confira o código no painel do PC de jogos.", http.StatusForbidden)
			return
		}
		f(w, r)
	}
}

func file(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		http.ServeFileFS(w, r, webFS, "web/"+name)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(v)
}

func (s *Server) Handler() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", local(file("panel.html")))
	m.HandleFunc("GET /api/state", local(s.state))
	m.HandleFunc("POST /api/config", local(s.setConfig))
	m.HandleFunc("POST /api/pause", local(func(w http.ResponseWriter, r *http.Request) {
		s.hub.TogglePause()
		s.state(w, r)
	}))
	m.HandleFunc("GET /overlay.js", file("overlay.js"))
	m.HandleFunc("GET /overlay.css", file("overlay.css"))
	m.HandleFunc("GET /pads/{name}", func(w http.ResponseWriter, r *http.Request) {
		file("pads/"+r.PathValue("name"))(w, r)
	})
	m.HandleFunc("GET /layouts.json", func(w http.ResponseWriter, r *http.Request) { writeJSON(w, layouts) })
	m.HandleFunc("GET /o/{token}", s.authed(file("overlay.html")))
	m.HandleFunc("GET /o/{token}/events", s.authed(s.events))
	for _, v := range []string{"teclado", "mouse", "controle"} {
		m.HandleFunc("GET /o/{token}/"+v, s.authed(file("overlay.html")))
	}
	return m
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	c := s.hub.Config()
	urls := []string{}
	for _, ip := range lanIPs() {
		urls = append(urls, fmt.Sprintf("http://%s:%d/o/%s", ip, c.Port, c.Token))
	}
	s.mu.Lock()
	clients := []string{}
	for ip := range s.clients {
		clients = append(clients, ip)
	}
	s.mu.Unlock()
	sort.Strings(clients)
	writeJSON(w, map[string]any{"config": c, "urls": urls, "clients": clients, "status": s.hub.Status()})
}

func (s *Server) setConfig(w http.ResponseWriter, r *http.Request) {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()
	old := s.hub.Config()
	c := old
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&c); err != nil {
		http.Error(w, "configuração inválida", http.StatusBadRequest)
		return
	}
	c.Port, c.Token, c.LastPad = old.Port, old.Token, old.LastPad
	c = c.sane()
	s.hub.SetConfig(c)
	if err := saveConfig(s.path, c); err != nil {
		http.Error(w, "não consegui salvar: "+err.Error(), http.StatusInternalServerError)
		return
	}
	s.state(w, r)
}

// rememberPad guarda em disco o último modelo de controle, para o automático
// acertar o desenho mesmo depois de reiniciar.
func (s *Server) rememberPad() {
	saved := s.hub.Config().LastPad
	for range time.Tick(5 * time.Second) {
		s.saveMu.Lock()
		if c := s.hub.Config(); c.LastPad != saved && saveConfig(s.path, c) == nil {
			saved = c.LastPad
		}
		s.saveMu.Unlock()
	}
}

// events transmite os estados por Server-Sent Events, só quando algo muda.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if !isLoopback(ip) {
		s.mu.Lock()
		s.clients[ip]++
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			if s.clients[ip]--; s.clients[ip] <= 0 {
				delete(s.clients, ip)
			}
			s.mu.Unlock()
		}()
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	rc := http.NewResponseController(w)
	view := r.URL.Query().Get("view")
	send := func(event string, data []byte) bool {
		rc.SetWriteDeadline(time.Now().Add(5 * time.Second))
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, data); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
	var lastLook Look
	var last []byte
	var lastSend time.Time
	tick := time.NewTicker(8 * time.Millisecond)
	defer tick.Stop()
	for {
		if look := s.hub.Look(view); look != lastLook {
			lastLook = look
			b, _ := json.Marshal(look)
			if !send("look", b) {
				return
			}
		}
		if b, _ := json.Marshal(s.hub.Frame(view)); !bytes.Equal(b, last) {
			last = b
			lastSend = time.Now()
			if !send("f", b) {
				return
			}
		} else if time.Since(lastSend) > 2*time.Second { // sinal de vida
			lastSend = time.Now()
			if !send("ping", []byte("1")) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-tick.C:
		}
	}
}

// lanIPs lista os IPs desta máquina, começando pelo da rota principal.
func lanIPs() []string {
	main := ""
	if c, err := net.Dial("udp4", "192.0.2.1:9"); err == nil { // UDP: não envia nada
		main = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	out := []string{}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			if ip := n.IP.To4(); ip != nil && ip.IsPrivate() && ip.String() != main {
				out = append(out, ip.String())
			}
		}
	}
	if main != "" && !strings.HasPrefix(main, "127.") {
		out = append([]string{main}, out...)
	}
	return out
}
