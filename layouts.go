package main

// Cada tecla é identificada pelo scancode físico (independe do idioma do
// Windows). Teclas "estendidas" (setas, Ctrl direito...) somam 0x100.
type Key struct {
	C int     `json:"c"` // scancode; 0 = espaço vazio
	W float64 `json:"w"` // largura, em unidades de tecla
	L string  `json:"l"` // texto
}

func k(c int, w float64, l string) Key { return Key{c, w, l} }
func gap(w float64) Key                { return Key{0, w, ""} }

// run cria teclas de largura 1 com scancodes consecutivos.
func run(first int, labels ...string) []Key {
	var out []Key
	for i, l := range labels {
		out = append(out, k(first+i, 1, l))
	}
	return out
}

func row(parts ...any) []Key {
	var out []Key
	for _, p := range parts {
		switch v := p.(type) {
		case Key:
			out = append(out, v)
		case []Key:
			out = append(out, v...)
		}
	}
	return out
}

func full(abnt bool) [][]Key {
	fn := row(k(0x01, 1, "Esc"), gap(1), run(0x3B, "F1", "F2", "F3", "F4"), gap(.5),
		run(0x3F, "F5", "F6", "F7", "F8"), gap(.5), run(0x43, "F9", "F10"), run(0x57, "F11", "F12"),
		gap(.25), k(0x137, 1, "Prt"), k(0x46, 1, "Scr"), k(0x21D, 1, "Pau"))
	grave, r2, r3, r4 := "'", []Key{}, []Key{}, []Key{}
	if abnt {
		r2 = row(run(0x1A, "´", "["), k(0x1C, 1.5, "Enter"))
		r3 = row(run(0x27, "Ç", "~"), k(0x2B, 1, "]"), k(0x1C, 1.25, ""))
		r4 = row(k(0x2A, 1.25, "Shift"), k(0x56, 1, "\\"), run(0x2C, "Z", "X", "C", "V", "B", "N", "M", ",", ".", ";"),
			k(0x73, 1, "/"), k(0x36, 1.75, "Shift"))
	} else {
		grave = "`"
		r2 = row(run(0x1A, "[", "]"), k(0x2B, 1.5, "\\"))
		r3 = row(run(0x27, ";", "'"), k(0x1C, 2.25, "Enter"))
		r4 = row(k(0x2A, 2.25, "Shift"), run(0x2C, "Z", "X", "C", "V", "B", "N", "M", ",", ".", "/"), k(0x36, 2.75, "Shift"))
	}
	return [][]Key{
		fn,
		row(k(0x29, 1, grave), run(0x02, "1", "2", "3", "4", "5", "6", "7", "8", "9", "0", "-", "="), k(0x0E, 2, "Back"),
			gap(.25), k(0x152, 1, "Ins"), k(0x147, 1, "Home"), k(0x149, 1, "PgUp")),
		row(k(0x0F, 1.5, "Tab"), run(0x10, "Q", "W", "E", "R", "T", "Y", "U", "I", "O", "P"), r2,
			gap(.25), k(0x153, 1, "Del"), k(0x14F, 1, "End"), k(0x151, 1, "PgDn")),
		row(k(0x3A, 1.75, "Caps"), run(0x1E, "A", "S", "D", "F", "G", "H", "J", "K", "L"), r3),
		row(r4, gap(1.25), k(0x148, 1, "↑")),
		row(k(0x1D, 1.25, "Ctrl"), k(0x15B, 1.25, "Win"), k(0x38, 1.25, "Alt"), k(0x39, 6.25, ""),
			k(0x138, 1.25, "AltGr"), k(0x15C, 1.25, "Win"), k(0x15D, 1.25, "Menu"), k(0x11D, 1.25, "Ctrl"),
			gap(.25), k(0x14B, 1, "←"), k(0x150, 1, "↓"), k(0x14D, 1, "→")),
	}
}

var layouts = map[string][][]Key{
	"wasd": {
		row(k(0x0F, 1.5, "Tab"), run(0x10, "Q", "W", "E", "R")),
		row(k(0x3A, 1.75, "Caps"), run(0x1E, "A", "S", "D", "F")),
		row(k(0x2A, 2.25, "Shift"), run(0x2C, "Z", "X", "C", "V")),
		row(k(0x1D, 1.5, "Ctrl"), k(0x38, 1.25, "Alt"), k(0x39, 3.5, "")),
	},
	"esquerda": {
		row(k(0x01, 1, "Esc"), run(0x02, "1", "2", "3", "4", "5", "6")),
		row(k(0x0F, 1.5, "Tab"), run(0x10, "Q", "W", "E", "R", "T")),
		row(k(0x3A, 1.75, "Caps"), run(0x1E, "A", "S", "D", "F", "G")),
		row(k(0x2A, 2.25, "Shift"), run(0x2C, "Z", "X", "C", "V", "B")),
		row(k(0x1D, 1.5, "Ctrl"), k(0x38, 1.25, "Alt"), k(0x39, 4.5, "")),
	},
	"completo":    full(true),
	"completo-us": full(false),
}

// layoutCodes: só as teclas visíveis saem deste PC; o resto nunca é enviado.
var layoutCodes = func() map[string]map[int]bool {
	out := map[string]map[int]bool{}
	for name, rows := range layouts {
		m := map[int]bool{}
		for _, r := range rows {
			for _, key := range r {
				if key.C != 0 {
					m[key.C] = true
				}
			}
		}
		out[name] = m
	}
	return out
}()
