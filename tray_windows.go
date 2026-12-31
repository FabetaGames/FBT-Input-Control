package main

import (
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

const (
	wmTray       = 0x8001
	wmTimer      = 0x0113
	menuPanel    = 1
	menuCopy     = 2
	menuPause    = 3
	menuExit     = 4
	nifAll       = 0x1 | 0x2 | 0x4 // mensagem, ícone, dica
	nifInfo      = 0x10
	nimAdd       = 0
	nimModify    = 1
	nimDelete    = 2
	trayInterval = 300 // ms entre conferências do estado de pausa
)

type notifyIcon struct {
	size             uint32
	hwnd             uintptr
	id               uint32
	flags            uint32
	callback         uint32
	icon             uintptr
	tip              [128]uint16
	state, stateMask uint32
	info             [256]uint16
	version          uint32
	infoTitle        [64]uint16
	infoFlags        uint32
	guid             [16]byte
	balloonIcon      uintptr
}

func setText(dst []uint16, s string) {
	u, _ := syscall.UTF16FromString(s)
	n := copy(dst[:len(dst)-1], u)
	clear(dst[n:])
}

func msgBox(text string, icon uintptr) {
	t, _ := syscall.UTF16PtrFromString(text)
	c, _ := syscall.UTF16PtrFromString(appName)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), icon)
}

func showError(text string) { msgBox(text, 0x10) }

// alreadyRunning usa um mutex nomeado; ele some sozinho quando o programa fecha.
func alreadyRunning() bool {
	n, _ := syscall.UTF16PtrFromString("Local\\FBTInputControl")
	_, _, err := kernel32.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(n)))
	return err == syscall.ERROR_ALREADY_EXISTS
}

func copyText(hwnd uintptr, s string) bool {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return false
	}
	size := uintptr(len(u) * 2)
	if ok, _, _ := user32.NewProc("OpenClipboard").Call(hwnd); ok == 0 {
		return false
	}
	defer user32.NewProc("CloseClipboard").Call()
	user32.NewProc("EmptyClipboard").Call()
	h, _, _ := kernel32.NewProc("GlobalAlloc").Call(2, size) // GMEM_MOVEABLE
	if h == 0 {
		return false
	}
	p, _, _ := kernel32.NewProc("GlobalLock").Call(h)
	kernel32.NewProc("RtlMoveMemory").Call(p, uintptr(unsafe.Pointer(&u[0])), size)
	kernel32.NewProc("GlobalUnlock").Call(h)
	r, _, _ := user32.NewProc("SetClipboardData").Call(13, h) // CF_UNICODETEXT
	return r != 0
}

// runTray mostra o ícone na bandeja e só retorna quando o usuário escolhe Sair.
func runTray(h *Hub, panel string, address func() string) {
	runtime.LockOSThread()
	inst, _, _ := kernel32.NewProc("GetModuleHandleW").Call(0)
	metric := func(i uintptr) uintptr { r, _, _ := user32.NewProc("GetSystemMetrics").Call(i); return r }
	loadIcon := func(name string) uintptr {
		n, _ := syscall.UTF16PtrFromString(name)
		r, _, _ := user32.NewProc("LoadImageW").Call(inst, uintptr(unsafe.Pointer(n)), 1, metric(49), metric(50), 0)
		return r
	}
	iconOn, iconPaused := loadIcon("APP"), loadIcon("PAUSED")
	shellNotify := shell32.NewProc("Shell_NotifyIconW")
	tb, _ := syscall.UTF16PtrFromString("TaskbarCreated")
	taskbarCreated, _, _ := user32.NewProc("RegisterWindowMessageW").Call(uintptr(unsafe.Pointer(tb)))

	var n notifyIcon
	n.size, n.id, n.callback = uint32(unsafe.Sizeof(n)), 1, wmTray
	paused, quit := false, false
	apply := func(op uintptr, title, text string) {
		n.flags, n.icon = nifAll, iconOn
		tip := appName + " - transmitindo"
		if paused {
			n.icon, tip = iconPaused, appName+" - PAUSADO"
		}
		setText(n.tip[:], tip)
		if text != "" {
			n.flags |= nifInfo
			n.infoFlags = 1 | 0x10 // informação, sem som
			setText(n.infoTitle[:], title)
			setText(n.info[:], text)
		}
		shellNotify.Call(op, uintptr(unsafe.Pointer(&n)))
	}
	menu := func(hwnd uintptr) {
		m, _, _ := user32.NewProc("CreatePopupMenu").Call()
		add := user32.NewProc("AppendMenuW")
		item := func(id uintptr, text string) {
			t, _ := syscall.UTF16PtrFromString(text)
			add.Call(m, 0, id, uintptr(unsafe.Pointer(t)))
		}
		item(menuPanel, "Abrir painel")
		item(menuCopy, "Copiar endereço do OBS")
		if paused {
			item(menuPause, "Retomar transmissão\tCtrl+Shift+F12")
		} else {
			item(menuPause, "Pausar transmissão\tCtrl+Shift+F12")
		}
		add.Call(m, 0x800, 0, 0) // separador
		item(menuExit, "Sair")
		user32.NewProc("SetMenuDefaultItem").Call(m, menuPanel, 0)
		var pt struct{ x, y int32 }
		user32.NewProc("GetCursorPos").Call(uintptr(unsafe.Pointer(&pt)))
		user32.NewProc("SetForegroundWindow").Call(hwnd) // sem isto o menu não fecha ao clicar fora
		cmd, _, _ := user32.NewProc("TrackPopupMenu").Call(m, 0x100|0x2, uintptr(pt.x), uintptr(pt.y), 0, hwnd, 0)
		user32.NewProc("DestroyMenu").Call(m)
		switch cmd {
		case menuPanel:
			openBrowser(panel)
		case menuCopy:
			if a := address(); a == "" {
				apply(nimModify, "Nenhuma rede encontrada", "Conecte este PC ao mesmo roteador do PC de stream.")
			} else if copyText(hwnd, a) {
				apply(nimModify, "Endereço copiado", a)
			}
		case menuPause:
			h.TogglePause()
		case menuExit:
			quit = true
		}
	}
	proc := syscall.NewCallback(func(hwnd, msg, wp, lp uintptr) uintptr {
		switch {
		case msg == wmTray && (lp == 0x0202 || lp == 0x0203): // clique esquerdo
			if lp == 0x0202 {
				openBrowser(panel)
			}
			return 0
		case msg == wmTray && lp == 0x0205: // clique direito
			menu(hwnd)
			return 0
		case msg == wmTimer:
			if p := h.Status().Paused; p != paused {
				paused = p
				if p {
					apply(nimModify, "Pausado", "Nada está sendo transmitido. Ctrl+Shift+F12 retoma.")
				} else {
					apply(nimModify, "Transmitindo", "Suas teclas voltaram a aparecer na live.")
				}
			}
			return 0
		case msg == taskbarCreated && taskbarCreated != 0: // o Explorer reiniciou
			apply(nimAdd, "", "")
			return 0
		}
		r, _, _ := pDefWindowProc.Call(hwnd, msg, wp, lp)
		return r
	})
	name, _ := syscall.UTF16PtrFromString("FBTInputControlTray")
	wc := wndClassEx{wndProc: proc, instance: inst, className: name}
	wc.size = uint32(unsafe.Sizeof(wc))
	user32.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		0, 0, 0, 0, 0, 0, 0, inst, 0)
	n.hwnd = hwnd
	apply(nimAdd, appName, "Rodando aqui na bandeja. Clique no ícone para abrir o painel.")
	user32.NewProc("SetTimer").Call(hwnd, 1, trayInterval, 0)

	var m winMsg
	get, disp := user32.NewProc("GetMessageW"), user32.NewProc("DispatchMessageW")
	for !quit {
		if r, _, _ := get.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0); int32(r) <= 0 {
			break
		}
		disp.Call(uintptr(unsafe.Pointer(&m)))
	}
	// Remover o ícone depende do Explorer responder; se ele travar, fechamos assim mesmo.
	done := make(chan struct{})
	go func() {
		shellNotify.Call(nimDelete, uintptr(unsafe.Pointer(&n)))
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
	}
}
