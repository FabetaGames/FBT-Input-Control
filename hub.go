package main

import (
	"math"
	"sort"
	"sync"
	"time"
)

// Toques mais curtos que isto são esticados, senão somem entre dois quadros do OBS.
const minHold = 50 * time.Millisecond

// Botões do mouse usam os mesmos mapas das teclas, com códigos próprios.
const (
	mouseL = 1001 + iota
	mouseR
	mouseM
	mouseX1
	mouseX2
)

// Bits dos botões do controle, por POSIÇÃO física (sul = A no Xbox, X no PS, B no Switch).
const (
	bSouth = 1 << iota
	bEast
	bWest
	bNorth
	bL1
	bR1
	bL2
	bR2
	bBack
	bStart
	bL3
	bR3
	bUp
	bDown
	bLeft
	bRight
	bGuide
	bExtra // touchpad / captura
	bMute
)

const padBits = 19

type Pad struct {
	Kind string  `json:"t"` // xbox, ps4, ps5, switch
	B    uint32  `json:"b"`
	LX   float64 `json:"lx"` // -1..1, Y positivo = para baixo
	LY   float64 `json:"ly"`
	RX   float64 `json:"rx"`
	RY   float64 `json:"ry"`
	LT   float64 `json:"lt"` // 0..1
	RT   float64 `json:"rt"`

	stream bool // envia relatórios sem parar; se silenciar, desligou
}

type press struct {
	down  bool
	until time.Time
}

type padState struct {
	pad    Pad
	ref    Pad       // último estado considerado "atividade"
	since  time.Time // quando conectou
	seen   time.Time // último relatório
	active time.Time // último uso de verdade; zero = nunca
	taps   [padBits]time.Time
}

type Hub struct {
	mu      sync.Mutex
	cfg     Config
	paused  bool
	keys    map[int]*press
	mx, my  int64 // movimento acumulado do mouse
	wheel   int64
	pads    map[string]*padState
	lastKey time.Time
	lastMou time.Time

	nativeUse  time.Time // último uso de um controle PS/Switch
	nativeGone time.Time // quando o último PS/Switch desligou
}

func newHub(c Config) *Hub {
	return &Hub{cfg: c, keys: map[int]*press{}, pads: map[string]*padState{}}
}

func (h *Hub) held(codes ...int) bool {
	for _, c := range codes {
		if p := h.keys[c]; p != nil && p.down {
			return true
		}
	}
	return false
}

func (h *Hub) Key(code int, down bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	if code >= mouseL {
		h.lastMou = now
	} else {
		h.lastKey = now
	}
	p := h.keys[code]
	if p == nil {
		if !down {
			return
		}
		p = &press{}
		h.keys[code] = p
	}
	if down && !p.down {
		p.until = now.Add(minHold)
		// Ctrl+Shift+F12 pausa/retoma a transmissão
		if code == 0x58 && h.held(0x1D, 0x11D) && h.held(0x2A, 0x36) {
			h.paused = !h.paused
		}
	}
	p.down = down
}

func (h *Hub) Move(dx, dy, wheel int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.lastMou = time.Now()
	if h.paused {
		return
	}
	h.mx += dx
	h.my += dy
	h.wheel += wheel
}

// ReleaseAll evita teclas "presas" quando o Windows engole a soltura (tela de bloqueio etc.).
func (h *Hub) ReleaseAll() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.keys = map[int]*press{}
}

func (h *Hub) SetPad(id string, p Pad) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	s := h.pads[id]
	if s == nil {
		s = &padState{ref: p, since: now}
		h.pads[id] = s
	}
	for i := range padBits {
		if bit := uint32(1) << i; p.B&bit != 0 && s.pad.B&bit == 0 {
			s.taps[i] = now.Add(minHold)
		}
	}
	far := func(a, b float64) bool { return math.Abs(a-b) > .15 }
	r := s.ref
	if p.B != r.B || far(p.LX, r.LX) || far(p.LY, r.LY) || far(p.RX, r.RX) || far(p.RY, r.RY) || far(p.LT, r.LT) || far(p.RT, r.RT) {
		s.ref, s.active = p, now
		if p.Kind != "xbox" {
			h.nativeUse = now
		}
	}
	s.pad, s.seen = p, now
}

func (h *Hub) RemovePad(id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropPad(id, time.Now())
}

func (h *Hub) dropPad(id string, now time.Time) {
	if s := h.pads[id]; s != nil && s.pad.Kind != "xbox" {
		h.nativeGone = now
	}
	delete(h.pads, id)
}

// dropSilent cobre o Bluetooth que cai sem o Windows avisar.
func (h *Hub) dropSilent(now time.Time) {
	for id, s := range h.pads {
		if s.pad.stream && now.Sub(s.seen) > 3*time.Second {
			h.dropPad(id, now)
		}
	}
}

// currentPad escolhe o controle em uso. O Steam e o DS4Windows criam um "Xbox
// virtual" que repete o controle PS/Switch e pode sobrar por um tempo depois que
// ele desliga. Por isso um Xbox só assume se for usado sozinho, ou se tiver sido
// ligado depois que o outro saiu.
func (h *Hub) currentPad(now time.Time) *padState {
	const echo = 1500 * time.Millisecond
	h.dropSilent(now)
	var native, xbox *padState
	recent := func(s *padState) time.Time {
		if s.active.After(s.since) {
			return s.active
		}
		return s.since
	}
	for _, s := range h.pads {
		best := &xbox
		if s.pad.Kind != "xbox" {
			best = &native
		}
		if *best == nil || recent(s).After(recent(*best)) {
			*best = s
		}
	}
	if xbox != nil {
		alone := xbox.active.After(h.nativeUse.Add(echo))
		if alone || native == nil && xbox.since.After(h.nativeGone) {
			return xbox
		}
	}
	return native
}

type Frame struct {
	Keys   []int  `json:"k"`
	Mouse  []int  `json:"m"`
	X      int64  `json:"x"`
	Y      int64  `json:"y"`
	Wheel  int64  `json:"w"`
	Pad    *Pad   `json:"p,omitempty"`
	Kind   string `json:"n,omitempty"` // modelo do último controle usado
	Paused bool   `json:"z,omitempty"`
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Frame monta só o que a visão pedida mostra; nada além disso sai do PC.
func (h *Hub) Frame(view string) Frame {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := time.Now()
	f := Frame{Keys: []int{}, Mouse: []int{}, Paused: h.paused}
	if h.paused {
		f.X, f.Y, f.Wheel = h.mx, h.my, h.wheel
		return f
	}
	kb, mouse, pad := h.shows(view)
	allowed := layoutCodes[h.cfg.Layout]
	for c, p := range h.keys {
		if !p.down && now.After(p.until) {
			delete(h.keys, c)
			continue
		}
		if c >= mouseL {
			if mouse {
				f.Mouse = append(f.Mouse, c)
			}
		} else if kb && allowed[c] {
			f.Keys = append(f.Keys, c)
		}
	}
	sort.Ints(f.Keys)
	sort.Ints(f.Mouse)
	if mouse {
		f.X, f.Y, f.Wheel = h.mx, h.my, h.wheel
	}
	s := h.currentPad(now)
	if s != nil {
		h.cfg.LastPad = s.pad.Kind
	}
	if pad {
		f.Kind = h.cfg.LastPad
	}
	if pad && s != nil {
		p := s.pad
		for i := range padBits {
			if now.Before(s.taps[i]) {
				p.B |= 1 << i
			}
		}
		p.LX, p.LY, p.RX, p.RY = round2(p.LX), round2(p.LY), round2(p.RX), round2(p.RY)
		p.LT, p.RT = round2(p.LT), round2(p.RT)
		f.Pad = &p
	}
	return f
}

// shows: cada URL pode forçar um único dispositivo; a URL geral segue o painel.
func (h *Hub) shows(view string) (kb, mouse, pad bool) {
	switch view {
	case "teclado":
		return true, false, false
	case "mouse":
		return false, true, false
	case "controle":
		return false, false, true
	}
	return h.cfg.Keyboard, h.cfg.Mouse, h.cfg.Pad
}

type Look struct {
	Keyboard bool   `json:"keyboard"`
	Mouse    bool   `json:"mouse"`
	Pad      bool   `json:"pad"`
	Layout   string `json:"layout"`
	Skin     string `json:"skin"`
	Shell    string `json:"shell"`
	PadHide  bool   `json:"padHide"`
	MouseCol string `json:"mouseColor"`
	Theme    string `json:"theme"`
	Accent   string `json:"accent"`
	Delay    int    `json:"delay"`
}

func (h *Hub) Look(view string) Look {
	h.mu.Lock()
	defer h.mu.Unlock()
	kb, m, p := h.shows(view)
	c := h.cfg
	return Look{kb, m, p, c.Layout, c.Skin, c.Shell, c.PadHide, c.MouseCol, c.Theme, c.Accent, c.Delay}
}

func (h *Hub) Config() Config {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.cfg
}

func (h *Hub) SetConfig(c Config) {
	h.mu.Lock()
	defer h.mu.Unlock()
	c.LastPad = h.cfg.LastPad
	h.cfg = c
}

func (h *Hub) TogglePause() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.paused = !h.paused
}

type Status struct {
	Paused   bool     `json:"paused"`
	Keyboard bool     `json:"keyboard"` // usado nos últimos 3 s
	Mouse    bool     `json:"mouse"`
	Pads     []string `json:"pads"`
}

func (h *Hub) Status() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	s := Status{Paused: h.paused, Pads: []string{},
		Keyboard: time.Since(h.lastKey) < 3*time.Second, Mouse: time.Since(h.lastMou) < 3*time.Second}
	h.dropSilent(time.Now())
	for _, p := range h.pads {
		s.Pads = append(s.Pads, p.pad.Kind)
	}
	sort.Strings(s.Pads)
	return s
}
