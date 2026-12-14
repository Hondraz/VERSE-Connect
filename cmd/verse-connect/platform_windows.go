//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/Hondraz/VERSE-Connect/internal/client"
)

func launchHelper(newExe, target string) error {
	return exec.Command(newExe, "--apply-update", newExe, target).Start()
}

func restart(target string) { _ = exec.Command(target).Start() }

// Minimal Win32 window matching the original client layout:
// status rows, update controls and a settings section.
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClass = user32.NewProc("RegisterClassExW")
	pCreateWindow  = user32.NewProc("CreateWindowExW")
	pDefWindowProc = user32.NewProc("DefWindowProcW")
	pGetMessage    = user32.NewProc("GetMessageW")
	pTranslate     = user32.NewProc("TranslateMessage")
	pDispatch      = user32.NewProc("DispatchMessageW")
	pSetText       = user32.NewProc("SetWindowTextW")
	pGetText       = user32.NewProc("GetWindowTextW")
	pShowWindow    = user32.NewProc("ShowWindow")
	pSetTimer      = user32.NewProc("SetTimer")
	pPostQuit      = user32.NewProc("PostQuitMessage")
	pSendMessage   = user32.NewProc("SendMessageW")
	pGetModule     = kernel32.NewProc("GetModuleHandleW")
	gdi32          = syscall.NewLazyDLL("gdi32.dll")
	pCreateBrush   = gdi32.NewProc("CreateSolidBrush")
	pSetTextColor  = gdi32.NewProc("SetTextColor")
	pSetBkColor    = gdi32.NewProc("SetBkColor")
	pSetBkMode     = gdi32.NewProc("SetBkMode")
)

const (
	wsOverlapped = 0x00CF0000
	wsVisible    = 0x10000000
	wsChild      = 0x40000000
	wsBorder     = 0x00800000
	bsPush       = 0x00000000
	bsCheck      = 0x00000002
	wmDestroy    = 0x0002
	wmCommand    = 0x0111
	wmTimer      = 0x0113
	wmCtlColor   = 0x0138 // WM_CTLCOLORSTATIC; EDIT/BTN are +1/+2
	bmGetCheck   = 0x00F0
	bmSetCheck   = 0x00F1
	swShow       = 5
	swHide       = 0
)

type wndClassEx struct {
	Size, Style            uint32
	WndProc                uintptr
	ClsExtra, WndExtra     int32
	Instance, Icon, Cursor uintptr
	Background             uintptr
	MenuName, ClassName    *uint16
	IconSm                 uintptr
}

type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

var (
	appRef    *App
	labels    = map[string]uintptr{}
	edits     = map[string]uintptr{}
	settingsH []uintptr
	btnToggle uintptr
	showSet   bool
)

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func control(class, text string, style uintptr, x, y, w, h int, parent, id uintptr) uintptr {
	hwnd, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(utf16(class))),
		uintptr(unsafe.Pointer(utf16(text))), wsChild|wsVisible|style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, 0, 0)
	return hwnd
}

func setText(hwnd uintptr, s string) {
	pSetText.Call(hwnd, uintptr(unsafe.Pointer(utf16(s))))
}

func getText(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := pGetText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 1024)
	return syscall.UTF16ToString(buf[:n])
}

func refresh() {
	st := appRef.state.get()
	conn := "Odpojeno (server nedostupný)"
	if st.Connected {
		conn = "Připojeno"
	}
	setText(labels["conn"], conn+" | fronta "+itoa(st.QueueLen))
	game := "Star Citizen vypnut"
	if st.GameRunning {
		game = "Star Citizen zapnut"
	}
	setText(labels["game"], game)
	setText(labels["ship"], "Loď: "+orDash(st.Ship))
	setText(labels["loc"], "Lokalita: "+orDash(st.Location))
	setText(labels["event"], "Událost: "+orDash(st.LastEvent))
	setText(labels["mission"], "Aktivní obchod: "+orDash(st.Mission))
	setText(labels["update"], st.UpdateInfo)
}

func orDash(s string) string {
	if s == "" {
		return "–"
	}
	return s
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmCtlColor, wmCtlColor + 1, wmCtlColor + 2:
		// VERSE dark theme: deep navy, light text.
		pSetTextColor.Call(wParam, 0x00F5EEDD)
		pSetBkColor.Call(wParam, 0x0022170B)
		pSetBkMode.Call(wParam, 1)
		brush, _, _ := pCreateBrush.Call(0x0022170B)
		return brush
	case wmDestroy:
		pPostQuit.Call(0)
		return 0
	case wmTimer:
		refresh()
		return 0
	case wmCommand:
		switch wParam & 0xffff {
		case 1: // Zkontrolovat aktualizace
			go appRef.checkUpdates(true)
		case 2: // Nainstalovat
			go appRef.installUpdate()
		case 3: // Nastavení toggle
			showSet = !showSet
			for _, h := range settingsH {
				if showSet {
					pShowWindow.Call(h, swShow)
				} else {
					pShowWindow.Call(h, swHide)
				}
			}
			if showSet {
				setText(btnToggle, "Skrýt nastavení")
			} else {
				setText(btnToggle, "Nastavení")
			}
		case 4: // Otevřít VERSE
			if appRef.cfg.ServerURL != "" {
				exec.Command("rundll32", "url.dll,FileProtocolHandler", appRef.cfg.ServerURL).Start()
			}
		case 5: // Podepsat release ZIP
			go func() {
				msg := appRef.signReleaseZIP()
				appRef.state.set(func(s *State) { s.UpdateInfo = msg })
			}()
		case 6: // Výsledek updatu
			refresh()
		case 7: // Uložit / spárovat
			checked, _, _ := pSendMessage.Call(edits["auto"], bmGetCheck, 0, 0)
			appRef.saveSettings(getText(edits["server"]), getText(edits["log"]),
				getText(edits["token"]), checked == 1)
			setText(edits["token"], "")
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func runUI(app *App) {
	appRef = app
	instance, _, _ := pGetModule.Call(0)
	className := utf16("VerseConnectWindow")
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc: syscall.NewCallback(wndProc), Instance: instance,
		Background: 6, ClassName: className} // COLOR_BTNFACE+1
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16("VERSE Connect "+client.Version))),
		wsOverlapped|wsVisible, 200, 200, 760, 560, 0, 0, instance, 0)

	y := 10
	row := func(key, text string) {
		labels[key] = control("STATIC", text, 0, 15, y, 710, 22, hwnd, 0)
		y += 28
	}
	row("title", "◉ VERSE CONNECT · INDUSTRIAL COMMAND CENTER")
	row("conn", "Připojuji…")
	row("game", "Star Citizen vypnut")
	row("ship", "Loď: –")
	row("loc", "Lokalita: –")
	row("event", "Událost: –")
	row("mission", "Aktivní obchod: –")
	row("updver", "AKTUALIZACE · verze "+client.Version)
	row("update", "Kontroluji aktualizace…")

	control("BUTTON", "Zkontrolovat aktualizace", bsPush, 15, y, 220, 30, hwnd, 1)
	control("BUTTON", "Nainstalovat", bsPush, 250, y, 150, 30, hwnd, 2)
	edits["auto"] = control("BUTTON", "Automatická instalace", bsCheck, 420, y+4, 220, 24, hwnd, 0)
	if app.cfg.AutoUpdateEnabled() {
		pSendMessage.Call(edits["auto"], bmSetCheck, 1, 0)
	}
	y += 42
	btnToggle = control("BUTTON", "Nastavení", bsPush, 15, y, 150, 30, hwnd, 3)
	control("BUTTON", "Otevřít VERSE", bsPush, 180, y, 150, 30, hwnd, 4)
	control("BUTTON", "Podepsat release ZIP", bsPush, 345, y, 190, 30, hwnd, 5)
	control("BUTTON", "Výsledek updatu", bsPush, 550, y, 175, 30, hwnd, 6)
	y += 45

	addSetting := func(label, key, value string) {
		l := control("STATIC", label, 0, 15, y, 710, 20, hwnd, 0)
		y += 24
		e := control("EDIT", value, wsBorder, 15, y, 710, 26, hwnd, 0)
		edits[key] = e
		settingsH = append(settingsH, l, e)
		y += 36
	}
	addSetting("Adresa VERSE serveru", "server", app.cfg.ServerURL)
	addSetting("Cesta k Game.log", "log", app.cfg.GameLog)
	addSetting("Token z VERSE /connect/ (jen při párování)", "token", "")
	save := control("BUTTON", "Uložit / spárovat", bsPush, 15, y, 180, 30, hwnd, 7)
	settingsH = append(settingsH, save)
	for _, h := range settingsH {
		pShowWindow.Call(h, swHide)
	}

	pSetTimer.Call(hwnd, 1, 1000, 0)
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 {
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
