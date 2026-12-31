package main

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io/fs"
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

// webVersion muda quando os arquivos da animação mudam; a página aberta no OBS
// se recarrega sozinha ao notar a diferença.
var webVersion = func() string {
	h := sha256.New()
	fs.WalkDir(webFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := webFS.ReadFile(p)
			h.Write(b)
		}
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)[:6])
}()

// wsFrame monta uma mensagem de texto WebSocket (servidor -> navegador, sem máscara).
func wsFrame(data []byte) []byte {
	n := len(data)
	out := make([]byte, 0, n+10)
	switch {
	case n < 126:
		out = append(out, 0x81, byte(n))
	case n < 1<<16:
		out = append(out, 0x81, 126, byte(n>>8), byte(n))
	default:
		out = binary.BigEndian.AppendUint64(append(out, 0x81, 127), uint64(n))
	}
	return append(out, data...)
}

// events transmite os estados, só quando algo muda. Usa WebSocket porque o
// navegador limita as outras conexões a 6 por endereço: com várias abas do painel
// ou fontes no OBS, o resto da página parava de carregar.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	key := r.Header.Get("Sec-WebSocket-Key")
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") || key == "" {
		http.Error(w, "websocket", http.StatusUpgradeRequired)
		return
	}
	conn, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, "websocket", http.StatusInternalServerError)
		return
	}
	defer conn.Close()
	conn.SetDeadline(time.Time{})
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n",
		base64.StdEncoding.EncodeToString(sum[:]))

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
	// A página nunca envia nada: qualquer byte é o aviso de fechamento.
	gone := make(chan struct{})
	go func() {
		conn.Read(make([]byte, 1))
		close(gone)
	}()

	view := r.URL.Query().Get("view")
	send := func(event string, data any) bool {
		b, _ := json.Marshal(map[string]any{"e": event, "d": data})
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_, err := conn.Write(wsFrame(b))
		return err == nil
	}
	if !send("version", webVersion) {
		return
	}
	var lastLook Look
	var last []byte
	lastSend := time.Now()
	tick := time.NewTicker(8 * time.Millisecond)
	defer tick.Stop()
	for {
		if look := s.hub.Look(view); look != lastLook {
			lastLook = look
			if !send("look", look) {
				return
			}
		}
		if b, _ := json.Marshal(s.hub.Frame(view)); !bytes.Equal(b, last) {
			last, lastSend = b, time.Now()
			if !send("f", json.RawMessage(b)) {
				return
			}
		} else if time.Since(lastSend) > 2*time.Second { // sinal de vida
			lastSend = time.Now()
			if !send("ping", 1) {
				return
			}
		}
		select {
		case <-gone:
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
