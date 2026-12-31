package main

import (
	"math"
	"time"
)

// runDemo simula alguém jogando, para posicionar a animação no OBS sem precisar jogar.
func runDemo(h *Hub) {
	keys := []int{0x11, 0x1E, 0x1F, 0x20, 0x39, 0x2A, 0x12, 0x13}
	btns := []uint32{bSouth, bEast, bWest, bNorth, bL1, bR1, bUp, bRight, bDown, bLeft, bStart, bL3}
	kind := h.Config().Skin
	if kind == "auto" {
		kind = "xbox"
	}
	for i := 0; ; i++ {
		t := float64(i) / 60
		step := i / 20
		for j, c := range keys {
			h.Key(c, (step*(j+3)/2)%5 == 0)
		}
		h.Key(mouseL, step%4 == 0)
		h.Key(mouseR, step%7 < 2)
		wheel := int64(0)
		if i%90 == 0 {
			wheel = 1
		}
		h.Move(int64(12*math.Cos(t*2)), int64(9*math.Sin(t*3)), wheel)
		h.SetPad("demo", Pad{Kind: kind, B: btns[step%len(btns)],
			LX: .9 * math.Cos(t*2), LY: .9 * math.Sin(t*2), RX: .6 * math.Sin(t*3), RY: .6 * math.Cos(t),
			LT: math.Max(0, math.Sin(t*2)), RT: math.Max(0, math.Cos(t*1.5))})
		time.Sleep(time.Second / 60)
	}
}
