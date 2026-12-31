package main

import (
	"fmt"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

// Captura por Raw Input (modo INPUTSINK): recebe tudo em segundo plano, sem
// hooks, sem injeção e sem tocar no processo do jogo.

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	wtsapi32 = syscall.NewLazyDLL("wtsapi32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")

	pDefWindowProc   = user32.NewProc("DefWindowProcW")
	pGetRawInputData = user32.NewProc("GetRawInputData")
	pGetRawDevInfo   = user32.NewProc("GetRawInputDeviceInfoW")
	pMapVirtualKey   = user32.NewProc("MapVirtualKeyW")
)

const (
	wmInput        = 0x00FF
	wmDeviceChange = 0x00FE
	wmWtsSession   = 0x02B1
	ridHeader      = 24 // sizeof(RAWINPUTHEADER) em 64 bits
)

type wndClassEx struct {
	size, style                        uint32
	wndProc                            uintptr
	clsExtra, wndExtra                 int32
	instance, icon, cursor, background uintptr
	menuName, className                *uint16
	iconSm                             uintptr
}

type winMsg struct {
	hwnd           uintptr
	message        uint32
	wParam, lParam uintptr
	time           uint32
	x, y           int32
	private        uint32
}

type rawDevice struct {
	page, usage uint16
	flags       uint32
	hwnd        uintptr
}

type rawHeader struct {
	typ, size uint32
	device    uintptr
	wParam    uintptr
}

type rawKeyboard struct {
	makeCode, flags, reserved, vkey uint16
	message, extra                  uint32
}

type rawMouse struct {
	flags, _                uint16
	buttonFlags, buttonData uint16
	rawButtons              uint32
	x, y                    int32
	extra                   uint32
}

type capture struct {
	hub          *Hub
	hid          map[uintptr]*hidParser
	buf          [2048]uint64
	absX, absY   int32
	absValid     bool
	wheelResidue int32
}

func startCapture(h *Hub) error {
	ready := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		c := &capture{hub: h, hid: map[uintptr]*hidParser{}}
		c.loop(ready)
	}()
	if err := <-ready; err != nil {
		return err
	}
	go pollXInput(h)
	return nil
}

func (c *capture) loop(ready chan error) {
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	name, _ := syscall.UTF16PtrFromString("FBTInputControlSink")
	proc := syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch uint32(msg) {
		case wmWtsSession: // bloqueio de tela, troca de usuário...
			c.hub.ReleaseAll()
			return 0
		case wmDeviceChange:
			if wp == 2 { // removido
				delete(c.hid, lp)
				c.hub.RemovePad(hidID(lp))
			}
			return 0
		}
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	})
	wc := wndClassEx{wndProc: proc, instance: inst, className: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	const hwndMessage = ^uintptr(2) // -3: janela invisível só de mensagens
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		0, 0, 0, 0, 0, hwndMessage, 0, inst, 0)
	if hwnd == 0 {
		ready <- fmt.Errorf("CreateWindowEx: %w", err)
		return
	}
	const sink = 0x100 | 0x2000 // RIDEV_INPUTSINK | RIDEV_DEVNOTIFY
	devs := []rawDevice{{1, 2, sink, hwnd}, {1, 6, sink, hwnd}, {1, 4, sink, hwnd}, {1, 5, sink, hwnd}}
	ok, _, err := user32.NewProc("RegisterRawInputDevices").Call(uintptr(unsafe.Pointer(&devs[0])), uintptr(len(devs)), unsafe.Sizeof(devs[0]))
	if ok == 0 {
		ready <- fmt.Errorf("RegisterRawInputDevices: %w", err)
		return
	}
	if reg := wtsapi32.NewProc("WTSRegisterSessionNotification"); reg.Find() == nil {
		reg.Call(hwnd, 0)
	}
	ready <- nil

	get, disp := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	var m winMsg
	for {
		r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		if m.message == wmInput {
			c.input(m.lParam)
			pDefWindowProc.Call(m.hwnd, wmInput, m.wParam, m.lParam) // libera o buffer do sistema
			continue
		}
		disp.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func hidID(dev uintptr) string { return fmt.Sprintf("hid%x", dev) }

func (c *capture) input(handle uintptr) {
	size := uint32(unsafe.Sizeof(c.buf))
	n, _, _ := pGetRawInputData.Call(handle, 0x10000003, uintptr(unsafe.Pointer(&c.buf[0])), uintptr(unsafe.Pointer(&size)), ridHeader)
	if int32(n) < ridHeader {
		return
	}
	hdr := (*rawHeader)(unsafe.Pointer(&c.buf[0]))
	body := unsafe.Pointer(&c.buf[ridHeader/8])
	switch hdr.typ {
	case 0:
		c.mouse((*rawMouse)(body))
	case 1:
		c.keyboard((*rawKeyboard)(body))
	case 2:
		c.gamepad(hdr.device, unsafe.Slice((*byte)(body), int(n)-ridHeader))
	}
}

func (c *capture) keyboard(k *rawKeyboard) {
	if k.vkey == 0xFF { // parte falsa de sequências como PrintScreen
		return
	}
	code := int(k.makeCode)
	switch {
	case code == 0: // tecla sintética (macro): deduz pela tecla virtual
		r, _, _ := pMapVirtualKey.Call(uintptr(k.vkey), 4)
		code = int(r & 0xFF)
		if r>>8 != 0 {
			code |= 0x100
		}
	case k.flags&4 != 0:
		code |= 0x200
	case k.flags&2 != 0:
		code |= 0x100
	}
	if code != 0 {
		c.hub.Key(code, k.flags&1 == 0)
	}
}

func (c *capture) mouse(m *rawMouse) {
	for i, code := range []int{mouseL, mouseR, mouseM, mouseX1, mouseX2} {
		if m.buttonFlags&(1<<(2*i)) != 0 {
			c.hub.Key(code, true)
		}
		if m.buttonFlags&(2<<(2*i)) != 0 {
			c.hub.Key(code, false)
		}
	}
	dx, dy := m.x, m.y
	if m.flags&1 != 0 { // coordenadas absolutas (máquina virtual, acesso remoto)
		px, py, valid := c.absX, c.absY, c.absValid
		c.absX, c.absY, c.absValid = m.x, m.y, true
		dx, dy = 0, 0
		if valid {
			dx, dy = (m.x-px)/32, (m.y-py)/32
		}
	}
	var wheel int32
	if m.buttonFlags&0x400 != 0 {
		c.wheelResidue += int32(int16(m.buttonData))
		wheel = c.wheelResidue / 120 // rodas de alta resolução mandam frações
		c.wheelResidue %= 120
	}
	if dx != 0 || dy != 0 || wheel != 0 {
		c.hub.Move(int64(dx), int64(dy), int64(wheel))
	}
}

func (c *capture) gamepad(dev uintptr, b []byte) {
	p, known := c.hid[dev]
	if !known {
		var info [8]uint32 // RID_DEVICE_INFO
		info[0] = 32
		size := uint32(32)
		pGetRawDevInfo.Call(dev, 0x2000000B, uintptr(unsafe.Pointer(&info[0])), uintptr(unsafe.Pointer(&size)))
		p = parserFor(info[2], info[3]) // nil = Xbox (via XInput) ou desconhecido
		c.hid[dev] = p
	}
	if p == nil || len(b) < 8 {
		return
	}
	size, count := int(*(*uint32)(unsafe.Pointer(&b[0]))), int(*(*uint32)(unsafe.Pointer(&b[4])))
	b = b[8:]
	for ; count > 0 && size > 0 && len(b) >= size; count-- {
		if pad, ok := p.parse(b[:size]); ok {
			c.hub.SetPad(hidID(dev), pad)
		}
		b = b[size:]
	}
}

func pollXInput(h *Hub) {
	var get uintptr
	for _, n := range []string{"xinput1_4.dll", "xinput1_3.dll", "xinput9_1_0.dll"} {
		dll, err := syscall.LoadLibrary(n)
		if err != nil {
			continue
		}
		// Ordinal 100 = XInputGetStateEx, que também informa o botão Xbox.
		get, _, _ = kernel32.NewProc("GetProcAddress").Call(uintptr(dll), 100)
		if get == 0 {
			get, _ = syscall.GetProcAddress(dll, "XInputGetState")
		}
		if get != 0 {
			break
		}
	}
	if get == 0 {
		return
	}
	var on [4]bool
	var retry [4]time.Time
	for ; ; time.Sleep(8 * time.Millisecond) {
		for i := range 4 {
			// Consultar portas vazias é caro no Windows; só a cada 2 s.
			if !on[i] && time.Now().Before(retry[i]) {
				continue
			}
			var st struct {
				packet         uint32
				buttons        uint16
				lt, rt         byte
				lx, ly, rx, ry int16
				_              uint32
			}
			id := fmt.Sprintf("x%d", i)
			if r, _, _ := syscall.SyscallN(get, uintptr(i), uintptr(unsafe.Pointer(&st))); r != 0 {
				if on[i] {
					h.RemovePad(id)
				}
				on[i], retry[i] = false, time.Now().Add(2*time.Second)
				continue
			}
			on[i] = true
			h.SetPad(id, parseXInput(st.buttons, st.lt, st.rt, st.lx, st.ly, st.rx, st.ry))
		}
	}
}

func openBrowser(url string) {
	op, _ := syscall.UTF16PtrFromString("open")
	u, _ := syscall.UTF16PtrFromString(url)
	shell32.NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(op)), uintptr(unsafe.Pointer(u)), 0, 0, 1)
}
