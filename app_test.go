package main

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSony(t *testing.T) {
	core := []byte{255, 0, 128, 128}
	btn := []byte{0x20 | 1, 1 | 0x80, 1 | 2} // X + diagonal cima-direita, L1+R3, PS+touch
	want := uint32(bSouth | bUp | bRight | bL1 | bR3 | bGuide | bExtra)
	mk := func(n int, parts ...any) []byte {
		b := make([]byte, n)
		for i := 0; i < len(parts); i += 2 {
			switch v := parts[i+1].(type) {
			case []byte:
				copy(b[parts[i].(int):], v)
			case int:
				b[parts[i].(int)] = byte(v)
			}
		}
		return b
	}
	cases := map[string]struct {
		pid uint32
		d   []byte
	}{
		"ps5 usb":        {0x0CE6, mk(64, 0, 1, 1, core, 5, 255, 8, btn)},
		"ps5 bt":         {0x0CE6, mk(78, 0, 0x31, 2, core, 6, 255, 9, btn)},
		"ps5 bt simples": {0x0CE6, mk(78, 0, 1, 1, core, 5, btn, 8, 255)},
		"ps4 usb":        {0x09CC, mk(64, 0, 1, 1, core, 5, btn, 8, 255)},
		"ps4 bt":         {0x09CC, mk(547, 0, 0x11, 1, 0xC0, 3, core, 7, btn, 10, 255)},
	}
	for name, c := range cases {
		p, ok := parserFor(0x054C, c.pid).parse(c.d)
		if !ok || p.B != want || p.LX != 1 || p.LY != -1 || p.RX != 0 || p.LT != 1 || p.RT != 0 {
			t.Errorf("%s: %+v ok=%v (quero B=%b)", name, p, ok, want)
		}
	}
	if _, ok := parserFor(0x054C, 0x0CE6).parse([]byte{1}); ok {
		t.Error("pacote curto aceito")
	}
}

func TestSwitch(t *testing.T) {
	h := parserFor(0x057E, 0x2009)
	pack := func(x, y int) []byte { return []byte{byte(x), byte(x>>8) | byte(y<<4), byte(y >> 4)} }
	mk := func(r, s, l byte, lx, ly int) []byte {
		b := append([]byte{0x30, 0, 0, r, s, l}, pack(lx, ly)...)
		return append(append(b, pack(2048, 2048)...), make([]byte, 52)...)
	}
	h.parse(mk(0, 0, 0, 2000, 2100))
	p, ok := h.parse(mk(0x08|0x80, 0x02, 0x02, 3400, 3500))
	if !ok || p.B != bEast|bR2|bStart|bUp || p.LX != 1 || p.LY != -1 || p.RT != 1 {
		t.Errorf("0x30: %+v", p)
	}
	p, ok = h.parse([]byte{0x3F, 0x02, 0x01, 2, 0xFF, 0xFF, 0, 0, 0, 0x80, 0, 0x80})
	if !ok || p.B != bEast|bBack|bRight || p.LX != 1 || p.LY != -1 || p.RX != 0 {
		t.Errorf("0x3F: %+v", p)
	}
}

func TestXInput(t *testing.T) {
	p := parseXInput(0x1001, 255, 0, -32768, 32767, 0, 0)
	if p.B != bSouth|bUp|bL2 || p.LX != -1 || p.LY != -1 || p.LT != 1 {
		t.Errorf("%+v", p)
	}
}

func TestHub(t *testing.T) {
	c := defaultConfig()
	c.Layout = "wasd"
	h := newHub(c)
	h.Key(0x11, true) // W: visível
	h.Key(0x18, true) // O: fora do layout
	if f := h.Frame("teclado"); len(f.Keys) != 1 || f.Keys[0] != 0x11 {
		t.Errorf("tecla fora do layout vazou: %v", f.Keys)
	}
	h.Key(0x11, false)
	if len(h.Frame("").Keys) != 1 {
		t.Error("toque rápido sumiu")
	}
	time.Sleep(minHold + 5*time.Millisecond)
	if len(h.Frame("").Keys) != 0 {
		t.Error("tecla presa")
	}
	if len(h.Frame("mouse").Keys) != 0 {
		t.Error("visão mouse recebeu teclas")
	}
	for _, code := range []int{0x1D, 0x2A, 0x58} {
		h.Key(code, true)
	}
	h.Move(50, 50, 1)
	f := h.Frame("")
	if !f.Paused || len(f.Keys) != 0 || f.X != 0 || f.Pad != nil {
		t.Errorf("pausa vazou: %+v", f)
	}
	h.Key(0x58, true) // repetição automática não pode despausar
	if !h.Status().Paused {
		t.Error("autorepeat alternou a pausa")
	}
}

func TestPadSelection(t *testing.T) {
	h := newHub(defaultConfig())
	kind := func() string {
		if p := h.Frame("").Pad; p != nil {
			return p.Kind
		}
		return ""
	}
	want := func(step, pad, last string) {
		t.Helper()
		if k := kind(); k != pad || h.Frame("").Kind != last {
			t.Errorf("%s: controle=%q último=%q; quero %q e %q", step, k, h.Frame("").Kind, pad, last)
		}
	}
	want("nada ligado", "", "xbox")
	h.SetPad("hid1", Pad{Kind: "ps5"})
	h.SetPad("x0", Pad{Kind: "xbox"}) // virtual do Steam, criado depois
	want("ligou o PS5", "ps5", "ps5")
	h.SetPad("hid1", Pad{Kind: "ps5", B: bSouth})
	h.SetPad("x0", Pad{Kind: "xbox", B: bSouth})
	want("uso repetido pelo virtual", "ps5", "ps5")
	h.RemovePad("hid1")
	want("PS5 desligou, virtual sobrou", "", "ps5")
	h.Key(0x11, true)
	want("clicou no teclado", "", "ps5")
	h.RemovePad("x0")
	want("tudo desligado", "", "ps5")
	h.SetPad("x0", Pad{Kind: "xbox"})
	want("ligou um Xbox de verdade", "xbox", "xbox")
	h.RemovePad("x0")
	h.SetPad("hid2", Pad{Kind: "switch", stream: true})
	want("ligou o Switch", "switch", "switch")
	h.pads["hid2"].seen = time.Now().Add(-4 * time.Second)
	want("Bluetooth caiu sem aviso", "", "switch")
}

func TestXboxTakesOver(t *testing.T) {
	h := newHub(defaultConfig())
	h.SetPad("hid1", Pad{Kind: "ps5"})
	h.SetPad("x0", Pad{Kind: "xbox"})
	h.nativeUse = time.Now().Add(-5 * time.Second)
	h.SetPad("x0", Pad{Kind: "xbox", B: bSouth})
	if p := h.Frame("").Pad; p == nil || p.Kind != "xbox" {
		t.Errorf("Xbox usado sozinho não assumiu: %+v", p)
	}
}

func TestAccess(t *testing.T) {
	h := newHub(defaultConfig())
	srv := newServer(h, filepath.Join(t.TempDir(), "c.json")).Handler()
	do := func(method, path, remote, host, body string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr, r.Host = remote, host
		if strings.HasPrefix(body, "{") {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		srv.ServeHTTP(w, r)
		return w.Code
	}
	ok := "/o/" + h.Config().Token
	for _, c := range []struct {
		m, p, ra, host, body string
		want                 int
	}{
		{"GET", "/", "127.0.0.1:1", "127.0.0.1:7331", "", 200},
		{"GET", "/api/state", "192.168.0.9:1", "192.168.0.8:7331", "", 403},
		{"GET", "/api/state", "127.0.0.1:1", "evil.com:7331", "", 403},
		{"POST", "/api/pause", "127.0.0.1:1", "127.0.0.1:7331", "x=1", 415},
		{"POST", "/api/config", "127.0.0.1:1", "localhost:7331", `{"token":"hackhack","theme":"zzz","delay":99999}`, 200},
		{"GET", ok, "192.168.0.9:1", "192.168.0.8:7331", "", 200},
		{"GET", ok + "/controle", "192.168.0.9:1", "192.168.0.8:7331", "", 200},
		{"GET", "/o/errado", "192.168.0.9:1", "192.168.0.8:7331", "", 403},
		{"GET", "/o/errado/events", "192.168.0.9:1", "192.168.0.8:7331", "", 403},
	} {
		if got := do(c.m, c.p, c.ra, c.host, c.body); got != c.want {
			t.Errorf("%s %s de %s (%s): %d, quero %d", c.m, c.p, c.ra, c.host, got, http.StatusOK)
		}
	}
	if c := h.Config(); "/o/"+c.Token != ok || c.Theme != "escuro" || c.Delay != 3000 {
		t.Errorf("config: %+v", c)
	}
}

func TestLayoutWidths(t *testing.T) {
	for _, n := range []string{"completo", "completo-us"} {
		for i, r := range layouts[n] {
			w := 0.0
			for _, key := range r {
				w += key.W
			}
			if i == 3 && w == 15 || i == 4 && w == 17.25 || w == 18.25 {
				continue
			}
			t.Errorf("%s linha %d: largura %v", n, i, w)
		}
	}
}

// Todo botão que cada controle possui precisa existir no desenho.
func TestPadArt(t *testing.T) {
	missing := map[string][]int{"xbox-preto": {6, 7, 18}, "xbox-branco": {6, 7, 18}, "ps5-preto": {6, 7}, "ps5-branco": {6, 7}, "switch": {18}}
	for name, skip := range missing {
		b, err := webFS.ReadFile("web/pads/" + name + ".svg")
		if err != nil {
			t.Fatal(err)
		}
		art := string(b)
		for i := range padBits {
			if has, want := strings.Contains(art, fmt.Sprintf(`data-b="%d"`, i)), !slices.Contains(skip, i); has != want {
				t.Errorf("%s: botão %d presente=%v", name, i, has)
			}
		}
		if analog := strings.Contains(art, `id="lt"`) && strings.Contains(art, `id="rt"`); analog != (name != "switch") {
			t.Errorf("%s: gatilhos analógicos=%v", name, analog)
		}
	}
}

func TestConfigMigration(t *testing.T) {
	dir := t.TempDir()
	old := defaultConfig()
	old.Accent = "#ff0000"
	if err := saveConfig(filepath.Join(dir, "InputLink", "config.json"), old); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "FBT Input Control", "config.json")
	c, first := loadConfig(path)
	if !first || c != old {
		t.Errorf("não migrou: %+v first=%v", c, first)
	}
	saveConfig(path, c)
	if _, first = loadConfig(path); first {
		t.Error("segunda execução tratada como primeira")
	}
}

func TestWebSocket(t *testing.T) {
	h := newHub(defaultConfig())
	srv := httptest.NewServer(newServer(h, filepath.Join(t.TempDir(), "c.json")).Handler())
	defer srv.Close()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(3 * time.Second))
	// chave e resposta do exemplo da RFC 6455
	fmt.Fprintf(conn, "GET /o/%s/events HTTP/1.1\r\nHost: x\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Version: 13\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n\r\n", h.Config().Token)
	h.Key(0x11, true)
	var got []byte
	buf := make([]byte, 4096)
	for !strings.Contains(string(got), `"k":[17]`) {
		n, err := conn.Read(buf)
		if err != nil {
			t.Fatalf("%v; recebido: %q", err, got)
		}
		got = append(got, buf[:n]...)
	}
	if !strings.Contains(string(got), "s3pPLMBiTxaQ9kYGzzhZRbK+xOo=") {
		t.Errorf("handshake: %q", got)
	}
	for _, n := range []int{5, 125, 126, 65535, 65536} {
		if f, head := wsFrame(make([]byte, n)), map[bool]int{true: 2, false: 4}[n < 126]; n < 65536 && len(f) != n+head || n == 65536 && len(f) != n+10 {
			t.Errorf("quadro de %d: %d bytes", n, len(f))
		}
	}
}
