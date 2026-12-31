package main

// Leitura passiva dos relatórios HID: o programa nunca escreve no controle.
// Formatos conferidos com os drivers hidapi do SDL.

type hidParser struct {
	kind string
	cal  [4]stickCal
}

func parserFor(vid, pid uint32) *hidParser {
	switch vid<<16 | pid {
	case 0x054C0CE6, 0x054C0DF2: // DualSense, DualSense Edge
		return &hidParser{kind: "ps5"}
	case 0x054C05C4, 0x054C09CC, 0x054C0BA0: // DualShock 4 v1, v2, adaptador USB
		return &hidParser{kind: "ps4"}
	case 0x057E2009: // Switch Pro Controller
		return &hidParser{kind: "switch"}
	}
	return nil
}

func d0(d []byte) byte {
	if len(d) == 0 {
		return 0
	}
	return d[0]
}

// Só os relatórios completos chegam sem parar; os simples do Bluetooth podem
// vir apenas quando algo muda, então o silêncio neles não quer dizer nada.
func (h *hidParser) parse(d []byte) (Pad, bool) {
	if h.kind == "switch" {
		p, ok := h.parseSwitch(d)
		p.stream = d0(d) == 0x30
		return p, ok
	}
	if len(d) < 10 {
		return Pad{}, false
	}
	switch {
	case d[0] == 0x01 && h.kind == "ps5" && len(d) == 64: // USB
		return streaming(sony(h.kind, d[1:5], d[5], d[6], d[8:11])), true
	case d[0] == 0x31 && h.kind == "ps5" && len(d) >= 12: // Bluetooth completo
		return streaming(sony(h.kind, d[2:6], d[6], d[7], d[9:12])), true
	case d[0] >= 0x11 && d[0] <= 0x19 && h.kind == "ps4" && len(d) >= 12: // Bluetooth completo
		if d[1]&0x80 == 0 { // pacote sem dados de botões (áudio)
			return Pad{}, false
		}
		return streaming(sony(h.kind, d[3:7], d[10], d[11], d[7:10])), true
	case d[0] == 0x01: // DS4 USB, ou qualquer um em Bluetooth simples
		return sony(h.kind, d[1:5], d[8], d[9], d[5:8]), true
	}
	return Pad{}, false
}

func streaming(p Pad) Pad { p.stream = true; return p }

// Hat 0..7 no sentido horário a partir de cima; 8+ = solto.
func hat(v byte) uint32 {
	t := [8]uint32{bUp, bUp | bRight, bRight, bRight | bDown, bDown, bDown | bLeft, bLeft, bLeft | bUp}
	if int(v) < len(t) {
		return t[v]
	}
	return 0
}

type bitmap struct {
	mask byte
	out  uint32
}

func bits(b byte, m []bitmap) (r uint32) {
	for _, e := range m {
		if b&e.mask != 0 {
			r |= e.out
		}
	}
	return
}

func axis8(v byte) float64 { return max(-1, min(1, (float64(v)-128)/127)) }

func sony(kind string, st []byte, l2, r2 byte, b []byte) Pad {
	p := Pad{Kind: kind, LX: axis8(st[0]), LY: axis8(st[1]), RX: axis8(st[2]), RY: axis8(st[3]),
		LT: float64(l2) / 255, RT: float64(r2) / 255}
	p.B = hat(b[0]&0xF) |
		bits(b[0], []bitmap{{0x10, bWest}, {0x20, bSouth}, {0x40, bEast}, {0x80, bNorth}}) |
		bits(b[1], []bitmap{{1, bL1}, {2, bR1}, {4, bL2}, {8, bR2}, {0x10, bBack}, {0x20, bStart}, {0x40, bL3}, {0x80, bR3}}) |
		bits(b[2], []bitmap{{1, bGuide}, {2, bExtra}})
	if kind == "ps5" { // no DS4 estes bits são um contador
		p.B |= bits(b[2], []bitmap{{4, bMute}})
	}
	return p
}

// O Switch Pro não informa centro/curso sem comandos de escrita, então
// aprendemos o centro na primeira leitura e o curso conforme o uso.
type stickCal struct {
	init     bool
	mid, ext float64
}

func (c *stickCal) norm(v, nominal, ext float64) float64 {
	if !c.init {
		c.init, c.mid, c.ext = true, nominal, ext
		if d := v - nominal; d < ext/4 && d > -ext/4 {
			c.mid = v
		}
	}
	d := v - c.mid
	c.ext = max(c.ext, d, -d)
	return d / c.ext
}

func (h *hidParser) parseSwitch(d []byte) (Pad, bool) {
	p := Pad{Kind: "switch"}
	if len(d) < 12 {
		return p, false
	}
	switch d[0] {
	case 0x30, 0x31, 0x21: // relatório completo
		p.B = bits(d[3], []bitmap{{1, bWest}, {2, bNorth}, {4, bSouth}, {8, bEast}, {0x40, bR1}, {0x80, bR2}}) |
			bits(d[4], []bitmap{{1, bBack}, {2, bStart}, {4, bR3}, {8, bL3}, {0x10, bGuide}, {0x20, bExtra}}) |
			bits(d[5], []bitmap{{1, bDown}, {2, bUp}, {4, bRight}, {8, bLeft}, {0x40, bL1}, {0x80, bL2}})
		ax := func(i int, s []byte) (x, y float64) {
			x = float64(int(s[0]) | int(s[1]&0xF)<<8)
			y = float64(int(s[1]>>4) | int(s[2])<<4)
			return h.cal[i].norm(x, 2048, 1200), -h.cal[i+1].norm(y, 2048, 1200)
		}
		p.LX, p.LY = ax(0, d[6:9])
		p.RX, p.RY = ax(2, d[9:12])
	case 0x3F: // Bluetooth simples
		p.B = bits(d[1], []bitmap{{1, bSouth}, {2, bEast}, {4, bWest}, {8, bNorth}, {0x10, bL1}, {0x20, bR1}, {0x40, bL2}, {0x80, bR2}}) |
			bits(d[2], []bitmap{{1, bBack}, {2, bStart}, {4, bL3}, {8, bR3}, {0x10, bGuide}, {0x20, bExtra}}) |
			hat(d[3])
		v := func(i int) float64 {
			x := (float64(int(d[4+2*i])|int(d[5+2*i])<<8) - 32768) / 32767
			return max(-1, min(1, x))
		}
		p.LX, p.LY, p.RX, p.RY = v(0), v(1), v(2), v(3)
	default:
		return p, false
	}
	if p.B&bL2 != 0 {
		p.LT = 1
	}
	if p.B&bR2 != 0 {
		p.RT = 1
	}
	return p, true
}

func parseXInput(b uint16, lt, rt byte, lx, ly, rx, ry int16) Pad {
	a := func(v int16) float64 { return max(-1, float64(v)/32767) }
	p := Pad{Kind: "xbox", LX: a(lx), LY: -a(ly), RX: a(rx), RY: -a(ry), LT: float64(lt) / 255, RT: float64(rt) / 255}
	p.B = bits(byte(b), []bitmap{{1, bUp}, {2, bDown}, {4, bLeft}, {8, bRight}, {0x10, bStart}, {0x20, bBack}, {0x40, bL3}, {0x80, bR3}}) |
		bits(byte(b>>8), []bitmap{{1, bL1}, {2, bR1}, {4, bGuide}, {0x10, bSouth}, {0x20, bEast}, {0x40, bWest}, {0x80, bNorth}})
	if lt > 30 {
		p.B |= bL2
	}
	if rt > 30 {
		p.B |= bR2
	}
	return p
}
