//go:build windows

package main

import (
	"os/exec"
	"syscall"
	"unsafe"

	"github.com/Hondraz/VERSE-Connect/internal/client"
)

// acquireSingleInstance prevents two copies fighting over the
// same queue.json/config (e.g. installer launching a new copy
// while the old one is still running). The second copy focuses
// the existing window and exits.
func acquireSingleInstance() bool {
	pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(utf16("VERSEConnectSingleInstance"))))
	if err, _, _ := pGetLastError.Call(); err == 183 { // ERROR_ALREADY_EXISTS
		if hwnd, _, _ := pFindWindow.Call(
			uintptr(unsafe.Pointer(utf16("VerseConnectWindow"))), 0); hwnd != 0 {
			pShowWindow.Call(hwnd, swShow)
			pSetForeground.Call(hwnd)
		}
		return false
	}
	return true
}

func launchHelper(newExe, target string) error {
	return exec.Command(newExe, "--apply-update", newExe, target).Start()
}

func restart(target string) { _ = exec.Command(target).Start() }

// Dark VERSE window: gradient background with an orbital motif,
// status cards, owner-drawn buttons and a readable checkbox.
// All network and log work happens in goroutines (see main.go);
// the UI thread only paints and reads a state snapshot once a
// second. Brushes and fonts are created once and reused — the
// previous version created a new GDI brush on every repaint of
// every label, leaking GDI objects until the window froze.
var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")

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
	pInvalidate    = user32.NewProc("InvalidateRect")
	pSetWindowPos  = user32.NewProc("SetWindowPos")
	pGetClientRect = user32.NewProc("GetClientRect")
	pLoadCursor    = user32.NewProc("LoadCursorW")
	pLoadIcon      = user32.NewProc("LoadIconW")
	pFillRect      = user32.NewProc("FillRect")
	pDrawText      = user32.NewProc("DrawTextW")
	pGetModule     = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex   = kernel32.NewProc("CreateMutexW")
	pGetLastError  = kernel32.NewProc("GetLastError")
	pFindWindow    = user32.NewProc("FindWindowW")
	pSetForeground = user32.NewProc("SetForegroundWindow")

	pCreateBrush  = gdi32.NewProc("CreateSolidBrush")
	pCreatePen    = gdi32.NewProc("CreatePen")
	pCreateFont   = gdi32.NewProc("CreateFontW")
	pSelectObject = gdi32.NewProc("SelectObject")
	pSetTextColor = gdi32.NewProc("SetTextColor")
	pSetBkColor   = gdi32.NewProc("SetBkColor")
	pSetBkMode    = gdi32.NewProc("SetBkMode")
	pEllipse      = gdi32.NewProc("Ellipse")
	pRoundRect    = gdi32.NewProc("RoundRect")
	pMoveTo       = gdi32.NewProc("MoveToEx")
	pLineTo       = gdi32.NewProc("LineTo")
	pGetStock     = gdi32.NewProc("GetStockObject")
	pDwmSetAttr   = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsOverlapped   = 0x00CF0000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsBorder       = 0x00800000
	wsClipChildren = 0x02000000
	bsOwnerDraw    = 0x0000000B
	ssCenterImage  = 0x00000200
	esAutoHScroll  = 0x00000080
	wmDestroy      = 0x0002
	wmEraseBg      = 0x0014
	wmSetFont      = 0x0030
	wmDrawItem     = 0x002B
	wmCommand      = 0x0111
	wmTimer        = 0x0113
	wmCtlColor     = 0x0138 // WM_CTLCOLORSTATIC; EDIT/BTN are +1/+2
	wmSize         = 0x0005
	swShow         = 5
	swHide         = 0
	dtCenter       = 0x00000001
	dtVCenter      = 0x00000004
	dtSingleLine   = 0x00000020
	dtLeft         = 0x00000000
	odsSelected    = 0x0001
	odsFocus       = 0x0010
	nullBrush      = 5
	nullPen        = 8
)

// COLORREF values (0x00BBGGRR).
const (
	colBgTop   = 0x00200F05 // #050f20
	colBgBot   = 0x004A2A0B // #0b2a4a
	colCard    = 0x003A2010 // #10203a
	colEdit    = 0x002E1A0C // #0c1a2e
	colText    = 0x00FFF4EA // #eaf4ff
	colMuted   = 0x00D8B69F // #9fb6d8
	colAccent  = 0x00F8BD38 // #38bdf8
	colGreen   = 0x0099D334 // #34d399
	colBtn     = 0x004A2A16 // #162a4a
	colBtnHot  = 0x00663A1E // #1e3a66
	colPrimary = 0x00A65E0E // #0e5ea6
	colBorder  = 0x00A66E2E // #2e6ea6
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

type rect struct{ Left, Top, Right, Bottom int32 }

type drawItem struct {
	CtlType, CtlID        uint32
	ItemID, Action, State uint32
	HwndItem, HDC         uintptr
	RcItem                rect
	ItemData              uintptr
}

var (
	appRef      *App
	mainHwnd    uintptr
	labels      = map[string]uintptr{}
	edits       = map[string]uintptr{}
	settingsH   []uintptr
	btnToggle   uintptr
	showSet     bool
	autoChecked bool
	textCache   = map[uintptr]string{}
	transparent = map[uintptr]bool{}
	mutedText   = map[uintptr]bool{}
	buttonText  = map[uintptr]string{}
	buttonPrim  = map[uintptr]bool{}
	brushBg     uintptr
	brushBands  []uintptr
	brushStar   uintptr
	brushCore   uintptr
	brushSat    uintptr
	penCore     uintptr
	pensOrbit   []uintptr
	brushCard   uintptr
	brushEdit   uintptr
	fontTitle   uintptr
	fontNormal  uintptr
	fontButton  uintptr
	fontSmall   uintptr
)

func utf16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func makeBrush(color uintptr) uintptr {
	b, _, _ := pCreateBrush.Call(color)
	return b
}

func makeFont(height, weight int) uintptr {
	f, _, _ := pCreateFont.Call(
		uintptr(int32(height)), 0, 0, 0, uintptr(weight), 0, 0, 0,
		1, 0, 0, 5, 0, uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	return f
}

func initTheme() {
	brushBg = makeBrush(colBgTop)
	// Gradient/star/orbit GDI objects are created once here and
	// reused by every repaint; paintBackground must not allocate.
	const bands = 48
	for i := 0; i < bands; i++ {
		brushBands = append(brushBands,
			makeBrush(lerpColor(colBgTop, colBgBot, float64(i)/bands)))
	}
	brushStar = makeBrush(0x00C8B48C)
	brushCore = makeBrush(colAccent)
	brushSat = makeBrush(colGreen)
	penCore = makePen(1, colAccent)
	for _, r := range []int{20, 34, 48} {
		pensOrbit = append(pensOrbit,
			makePen(1, lerpColor(colAccent, colBgTop, float64(r)/70)))
	}
	brushCard = makeBrush(colCard)
	brushEdit = makeBrush(colEdit)
	fontTitle = makeFont(-26, 700)
	fontNormal = makeFont(-17, 400)
	fontButton = makeFont(-16, 600)
	fontSmall = makeFont(-15, 400)
}

func control(class, text string, style uintptr, x, y, w, h int, parent, id uintptr) uintptr {
	hwnd, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(utf16(class))),
		uintptr(unsafe.Pointer(utf16(text))), wsChild|wsVisible|style,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), parent, id, 0, 0)
	pSendMessage.Call(hwnd, wmSetFont, fontNormal, 1)
	return hwnd
}

// setText only touches the control when the text actually
// changed, so the once-a-second refresh does not repaint the
// whole window (and cannot exhaust GDI objects).
func setText(hwnd uintptr, s string) {
	if textCache[hwnd] == s {
		return
	}
	textCache[hwnd] = s
	pSetText.Call(hwnd, uintptr(unsafe.Pointer(utf16(s))))
}

func getText(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := pGetText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 1024)
	return syscall.UTF16ToString(buf[:n])
}

func refresh() {
	// Never block the message loop on the state lock: if a
	// background goroutine holds it, skip this tick.
	st, ok := appRef.state.tryGet()
	if !ok {
		return
	}
	conn := "Odpojeno (server nedostupný)"
	if st.Connected {
		conn = "Připojeno"
	}
	setText(labels["conn"], "  "+conn+"  ·  fronta "+itoa(st.QueueLen))
	game := "Star Citizen vypnut"
	if st.GameRunning {
		game = "Star Citizen zapnut"
	}
	setText(labels["game"], "  "+game)
	setText(labels["ship"], "  Loď: "+orDash(st.Ship))
	setText(labels["loc"], "  Lokalita: "+orDash(st.Location))
	setText(labels["event"], "  Událost: "+orDash(st.LastEvent))
	setText(labels["mission"], "  Aktivní obchod: "+orDash(st.Mission))
	setText(labels["update"], "  "+st.UpdateInfo)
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

func lerpColor(a, b uintptr, t float64) uintptr {
	ch := func(c uintptr, shift uint) float64 { return float64((c >> shift) & 0xff) }
	mix := func(shift uint) uintptr {
		return uintptr(ch(a, shift) + (ch(b, shift)-ch(a, shift))*t)
	}
	return mix(0) | mix(8)<<8 | mix(16)<<16
}

// paintBackground draws the vertical gradient, a star field and
// the orbital VERSE motif in the header.
func paintBackground(hwnd, hdc uintptr) {
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right), int(rc.Bottom)
	bands := len(brushBands)
	for i := 0; i < bands; i++ {
		y0 := h * i / bands
		y1 := h*(i+1)/bands + 1
		band := rect{0, int32(y0), int32(w), int32(y1)}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&band)), brushBands[i])
	}
	// Stars, deterministic pseudo-random positions.
	for i := 0; i < 90; i++ {
		x := (i*197 + 53) % max(w, 1)
		y := (i*131 + 29) % max(h, 1)
		sz := int32(1 + i%2)
		dot := rect{int32(x), int32(y), int32(x) + sz, int32(y) + sz}
		pFillRect.Call(hdc, uintptr(unsafe.Pointer(&dot)), brushStar)
	}
	// Orbit rings around a glowing core, top right.
	cx, cy := w-86, 52
	hollow, _, _ := pGetStock.Call(nullBrush)
	oldBrush, _, _ := pSelectObject.Call(hdc, hollow)
	for i, r := range []int{20, 34, 48} {
		oldPen, _, _ := pSelectObject.Call(hdc, pensOrbit[i])
		pEllipse.Call(hdc, uintptr(cx-r), uintptr(cy-r*2/3), uintptr(cx+r), uintptr(cy+r*2/3))
		pSelectObject.Call(hdc, oldPen)
	}
	old, _, _ := pSelectObject.Call(hdc, brushCore)
	oldPen, _, _ := pSelectObject.Call(hdc, penCore)
	pEllipse.Call(hdc, uintptr(cx-7), uintptr(cy-7), uintptr(cx+7), uintptr(cy+7))
	pSelectObject.Call(hdc, brushSat)
	pEllipse.Call(hdc, uintptr(cx+40), uintptr(cy-26), uintptr(cx+49), uintptr(cy-17))
	pSelectObject.Call(hdc, old)
	pSelectObject.Call(hdc, oldPen)
	_ = oldBrush
}

func makePen(width int, color uintptr) uintptr {
	p, _, _ := pCreatePen.Call(0, uintptr(width), color)
	return p
}

var pDeleteObject = gdi32.NewProc("DeleteObject")

func deleteObject(h uintptr) { pDeleteObject.Call(h) }

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// drawButton paints owner-drawn buttons and the checkbox in the
// same dark style; native buttons would stay light grey.
func drawButton(di *drawItem) {
	hdc := di.HDC
	rc := di.RcItem
	pressed := di.State&odsSelected != 0
	isCheck := di.CtlID == 8
	fill := uintptr(colBtn)
	if buttonPrim[di.HwndItem] {
		fill = colPrimary
	}
	if pressed {
		fill = colBtnHot
	}
	if isCheck {
		fill = colCard
	}
	brush := makeBrush(fill)
	pen := makePen(1, colBorder)
	oldBrush, _, _ := pSelectObject.Call(hdc, brush)
	oldPen, _, _ := pSelectObject.Call(hdc, pen)
	pRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top),
		uintptr(rc.Right), uintptr(rc.Bottom), 12, 12)
	pSelectObject.Call(hdc, oldBrush)
	pSelectObject.Call(hdc, oldPen)
	deleteObject(brush)
	deleteObject(pen)

	pSetBkMode.Call(hdc, 1) // transparent
	pSetTextColor.Call(hdc, colText)
	oldFont, _, _ := pSelectObject.Call(hdc, fontButton)
	text := buttonText[di.HwndItem]
	if isCheck {
		// Checkbox square with a green tick when enabled.
		box := rect{rc.Left + 12, rc.Top + 8, rc.Left + 32, rc.Bottom - 8}
		boxBrush := makeBrush(colEdit)
		boxPen := makePen(1, colAccent)
		ob, _, _ := pSelectObject.Call(hdc, boxBrush)
		op, _, _ := pSelectObject.Call(hdc, boxPen)
		pRoundRect.Call(hdc, uintptr(box.Left), uintptr(box.Top),
			uintptr(box.Right), uintptr(box.Bottom), 5, 5)
		if autoChecked {
			tick := makePen(3, colGreen)
			prevPen, _, _ := pSelectObject.Call(hdc, tick)
			pMoveTo.Call(hdc, uintptr(box.Left+4), uintptr(box.Top+10), 0)
			pLineTo.Call(hdc, uintptr(box.Left+8), uintptr(box.Bottom-5))
			pLineTo.Call(hdc, uintptr(box.Right-3), uintptr(box.Top+4))
			pSelectObject.Call(hdc, prevPen) // unselect before delete
			deleteObject(tick)
		}
		pSelectObject.Call(hdc, ob)
		pSelectObject.Call(hdc, op)
		deleteObject(boxBrush)
		deleteObject(boxPen)
		textRc := rect{rc.Left + 42, rc.Top, rc.Right - 6, rc.Bottom}
		pDrawText.Call(hdc, uintptr(unsafe.Pointer(utf16(text))), uintptr(len([]rune(text))),
			uintptr(unsafe.Pointer(&textRc)), dtLeft|dtVCenter|dtSingleLine)
	} else {
		pDrawText.Call(hdc, uintptr(unsafe.Pointer(utf16(text))), uintptr(len([]rune(text))),
			uintptr(unsafe.Pointer(&rc)), dtCenter|dtVCenter|dtSingleLine)
	}
	pSelectObject.Call(hdc, oldFont)
}

func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmEraseBg:
		paintBackground(hwnd, wParam)
		return 1
	case wmSize:
		pInvalidate.Call(hwnd, 0, 1)
		return 0
	case wmDrawItem:
		var p unsafe.Pointer
		*(*uintptr)(unsafe.Pointer(&p)) = lParam
		drawButton((*drawItem)(p))
		return 1
	case wmCtlColor, wmCtlColor + 1, wmCtlColor + 2:
		// Cached brushes only — never allocate here, this runs
		// on every repaint.
		pSetBkMode.Call(wParam, 1)
		if mutedText[lParam] {
			pSetTextColor.Call(wParam, colMuted)
		} else {
			pSetTextColor.Call(wParam, colText)
		}
		if transparent[lParam] {
			b, _, _ := pGetStock.Call(nullBrush)
			return b
		}
		if message == wmCtlColor+1 { // EDIT
			return brushEdit
		}
		return brushCard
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
				buttonText[btnToggle] = "Skrýt nastavení"
				pSetWindowPos.Call(hwnd, 0, 0, 0, 800, 716, 0x0002|0x0004)
			} else {
				buttonText[btnToggle] = "Nastavení"
				pSetWindowPos.Call(hwnd, 0, 0, 0, 800, 506, 0x0002|0x0004)
			}
			pInvalidate.Call(btnToggle, 0, 1)
			pInvalidate.Call(hwnd, 0, 1)
		case 4: // Otevřít VERSE
			url := appRef.getCfg().ServerURL
			if url != "" {
				go exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
			}
		case 5: // Podepsat release ZIP
			go func() {
				msg := appRef.signReleaseZIP()
				appRef.state.set(func(s *State) { s.UpdateInfo = msg })
			}()
		case 6: // Výsledek updatu
			refresh()
		case 7: // Uložit / spárovat
			server, logPath, token := getText(edits["server"]),
				getText(edits["log"]), getText(edits["token"])
			setText(edits["token"], "")
			go appRef.saveSettings(server, logPath, token, autoChecked)
		case 8: // Automatická instalace checkbox
			autoChecked = !autoChecked
			pInvalidate.Call(edits["auto"], 0, 1)
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func runUI(app *App) {
	appRef = app
	autoChecked = app.getCfg().AutoUpdateEnabled()
	initTheme()
	instance, _, _ := pGetModule.Call(0)
	cursor, _, _ := pLoadCursor.Call(0, 32512)
	icon, _, _ := pLoadIcon.Call(0, 32512)
	className := utf16("VerseConnectWindow")
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})),
		WndProc: syscall.NewCallback(wndProc), Instance: instance,
		Icon: icon, Cursor: cursor, Background: brushBg,
		ClassName: className, IconSm: icon}
	pRegisterClass.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindow.Call(0, uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(utf16("VERSE Connect "+client.Version))),
		wsOverlapped|wsVisible|wsClipChildren, 200, 120, 800, 506, 0, 0, instance, 0)
	mainHwnd = hwnd
	// Dark title bar to match the window.
	dark := int32(1)
	pDwmSetAttr.Call(hwnd, 20, uintptr(unsafe.Pointer(&dark)), 4)
	pDwmSetAttr.Call(hwnd, 19, uintptr(unsafe.Pointer(&dark)), 4)

	plain := func(text string, x, y, w, h int, font uintptr, muted bool) uintptr {
		c := control("STATIC", text, ssCenterImage, x, y, w, h, hwnd, 0)
		transparent[c] = true
		mutedText[c] = muted
		pSendMessage.Call(c, wmSetFont, font, 1)
		return c
	}
	card := func(key, text string, x, y, w int) {
		labels[key] = control("STATIC", text, ssCenterImage, x, y, w, 40, hwnd, 0)
	}
	button := func(text string, x, y, w, id int, primary bool) uintptr {
		b := control("BUTTON", text, bsOwnerDraw, x, y, w, 38, hwnd, uintptr(id))
		buttonText[b] = text
		buttonPrim[b] = primary
		return b
	}

	plain("◉ VERSE CONNECT", 22, 14, 520, 36, fontTitle, false)
	plain("INDUSTRIAL COMMAND CENTER · loď, lokalita a obchody z Game.log",
		22, 50, 620, 22, fontSmall, true)

	card("conn", "  Připojuji…", 20, 86, 368)
	card("game", "  Star Citizen vypnut", 398, 86, 368)
	card("ship", "  Loď: –", 20, 134, 368)
	card("loc", "  Lokalita: –", 398, 134, 368)
	card("event", "  Událost: –", 20, 182, 746)
	card("mission", "  Aktivní obchod: –", 20, 230, 746)

	plain("AKTUALIZACE · verze "+client.Version, 22, 282, 500, 22, fontButton, true)
	card("update", "  Kontroluji aktualizace…", 20, 306, 746)

	button("Zkontrolovat aktualizace", 20, 358, 238, 1, false)
	button("Nainstalovat", 268, 358, 150, 2, true)
	edits["auto"] = button("Automatická instalace", 428, 358, 338, 8, false)

	btnToggle = button("Nastavení", 20, 406, 170, 3, false)
	button("Otevřít VERSE", 200, 406, 170, 4, false)
	button("Podepsat release ZIP", 380, 406, 206, 5, false)
	button("Výsledek updatu", 596, 406, 170, 6, false)

	y := 460
	addSetting := func(label, key, value string) {
		l := plain(label, 22, y, 740, 20, fontSmall, true)
		y += 24
		e := control("EDIT", value, wsBorder|esAutoHScroll, 20, y, 746, 34, hwnd, 0)
		edits[key] = e
		settingsH = append(settingsH, l, e)
		y += 44
	}
	addSetting("Adresa VERSE serveru", "server", app.getCfg().ServerURL)
	addSetting("Cesta k Game.log", "log", app.getCfg().GameLog)
	addSetting("Token z VERSE /connect/ (jen při párování)", "token", "")
	save := button("Uložit / spárovat", 20, y, 200, 7, true)
	settingsH = append(settingsH, save)
	for _, h := range settingsH {
		pShowWindow.Call(h, swHide)
	}

	refresh()
	pSetTimer.Call(hwnd, 1, 1000, 0)
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || r == ^uintptr(0) { // WM_QUIT or error (-1)
			break
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
