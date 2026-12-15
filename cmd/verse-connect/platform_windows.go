//go:build windows

package main

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Hondraz/VERSE-Connect/internal/client"
)

// The window, its message queue and every control belong to the
// OS thread that created them. Without LockOSThread the Go
// scheduler may resume the main goroutine on a different thread
// after a blocking GetMessage call; GetMessage there waits on an
// empty queue forever while the real window queue is never
// pumped — the window freezes at startup and on the first click
// (Nastavení). Lock the main goroutine to its thread for life.
func init() { runtime.LockOSThread() }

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
//
// Rendering model (1.3.5): the parent window paints ALL text
// itself in WM_PAINT, double-buffered. The previous design used
// transparent STATIC child controls over a gradient painted in
// WM_ERASEBKGND with WS_CLIPCHILDREN: the background erase never
// touched the area under the labels and the labels painted with
// a transparent background, so old glyphs were never erased and
// new text piled up on top of the old (title, subtitle and the
// AKTUALIZACE heading in the 1.3.4 screenshot). With no STATIC
// controls there is nothing transparent left to go stale: every
// repaint redraws the full card/header area from scratch in an
// off-screen bitmap and blits it, so overlap is impossible.
//
// Threading model: wndProc only paints and posts messages. Every
// action (button commands, timer refresh, settings toggle with
// its ShowWindow/SetWindowPos) runs in the message loop, outside
// the syscall callback, so no Win32 call made while handling a
// message can synchronously re-enter wndProc (WM_SIZE/WM_PAINT/
// WM_CTLCOLOR during a resize) and wedge the loop — clicking
// Nastavení froze 1.3.4 exactly there. All network and log work
// happens in goroutines (see main.go); brushes, pens and fonts
// are created once and reused.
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
	pPostMessage   = user32.NewProc("PostMessageW")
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
	pBeginPaint    = user32.NewProc("BeginPaint")
	pEndPaint      = user32.NewProc("EndPaint")
	pGetModule     = kernel32.NewProc("GetModuleHandleW")
	pCreateMutex   = kernel32.NewProc("CreateMutexW")
	pGetLastError  = kernel32.NewProc("GetLastError")
	pFindWindow    = user32.NewProc("FindWindowW")
	pSetForeground = user32.NewProc("SetForegroundWindow")

	pCreateBrush    = gdi32.NewProc("CreateSolidBrush")
	pCreatePen      = gdi32.NewProc("CreatePen")
	pCreateFont     = gdi32.NewProc("CreateFontW")
	pSelectObject   = gdi32.NewProc("SelectObject")
	pDeleteObject   = gdi32.NewProc("DeleteObject")
	pSetTextColor   = gdi32.NewProc("SetTextColor")
	pSetBkColor     = gdi32.NewProc("SetBkColor")
	pSetBkMode      = gdi32.NewProc("SetBkMode")
	pEllipse        = gdi32.NewProc("Ellipse")
	pRoundRect      = gdi32.NewProc("RoundRect")
	pMoveTo         = gdi32.NewProc("MoveToEx")
	pLineTo         = gdi32.NewProc("LineTo")
	pGetStock       = gdi32.NewProc("GetStockObject")
	pCreateCompatDC = gdi32.NewProc("CreateCompatibleDC")
	pCreateCompatBm = gdi32.NewProc("CreateCompatibleBitmap")
	pBitBlt         = gdi32.NewProc("BitBlt")
	pDeleteDC       = gdi32.NewProc("DeleteDC")
	pDwmSetAttr     = dwmapi.NewProc("DwmSetWindowAttribute")
)

const (
	wsOverlapped   = 0x00CF0000
	wsVisible      = 0x10000000
	wsChild        = 0x40000000
	wsBorder       = 0x00800000
	wsTabStop      = 0x00010000
	wsClipChildren = 0x02000000
	bsOwnerDraw    = 0x0000000B
	esAutoHScroll  = 0x00000080
	wmDestroy      = 0x0002
	wmSize         = 0x0005
	wmPaint        = 0x000F
	wmEraseBg      = 0x0014
	wmSetFont      = 0x0030
	wmDrawItem     = 0x002B
	wmCommand      = 0x0111
	wmTimer        = 0x0113
	wmCtlColor     = 0x0138 // WM_CTLCOLORSTATIC; EDIT/BTN are +1/+2
	wmAppCommand   = 0x8001 // WM_APP+1: deferred button action
	swShow         = 5
	swHide         = 0
	dtCenter       = 0x00000001
	dtVCenter      = 0x00000004
	dtSingleLine   = 0x00000020
	dtEllipsis     = 0x00008000
	dtLeft         = 0x00000000
	odsSelected    = 0x0001
	srcCopy        = 0x00CC0020
	nullBrush      = 5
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

type paintStruct struct {
	Hdc         uintptr
	Erase       int32
	RcPaint     rect
	Restore     int32
	IncUpdate   int32
	RgbReserved [32]byte
}

type drawItem struct {
	CtlType, CtlID        uint32
	ItemID, Action, State uint32
	HwndItem, HDC         uintptr
	RcItem                rect
	ItemData              uintptr
}

type settingLabel struct {
	text string
	y    int32
}

// cardRects is the single source of truth for the status cards:
// paintWindow draws them and refresh invalidates exactly the
// card whose text changed.
var cardRects = map[string]rect{
	"conn":    {20, 86, 388, 126},
	"game":    {398, 86, 766, 126},
	"ship":    {20, 134, 388, 174},
	"loc":     {398, 134, 766, 174},
	"event":   {20, 182, 766, 222},
	"mission": {20, 230, 766, 270},
	"update":  {20, 306, 766, 346},
}

var (
	appRef      *App
	mainHwnd    uintptr
	edits       = map[string]uintptr{}
	settingsH   []uintptr // settings EDIT controls + save button
	setLabels   []settingLabel
	btnToggle   uintptr
	showSet     bool
	autoChecked bool
	serverURL   string // cached; GUI never waits on cfgMu
	dynText     = map[string]string{
		"conn":    "Připojuji…",
		"game":    "Star Citizen vypnut",
		"ship":    "Loď: –",
		"loc":     "Lokalita: –",
		"event":   "Událost: –",
		"mission": "Aktivní obchod: –",
		"update":  "Kontroluji aktualizace…",
	}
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
	brushBtn    uintptr
	brushBtnHot uintptr
	brushPrim   uintptr
	penBorder   uintptr
	penAccent   uintptr
	penTick     uintptr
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

func makePen(width int, color uintptr) uintptr {
	p, _, _ := pCreatePen.Call(0, uintptr(width), color)
	return p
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
	// reused by every repaint; painting must not allocate.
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
	brushBtn = makeBrush(colBtn)
	brushBtnHot = makeBrush(colBtnHot)
	brushPrim = makeBrush(colPrimary)
	penBorder = makePen(1, colBorder)
	penAccent = makePen(1, colAccent)
	penTick = makePen(3, colGreen)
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

func getText(hwnd uintptr) string {
	buf := make([]uint16, 1024)
	n, _, _ := pGetText.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), 1024)
	return syscall.UTF16ToString(buf[:n])
}

// refresh runs in the message loop (never inside wndProc) once a
// second. It never blocks on the state lock and only invalidates
// the cards whose text actually changed, without background
// erase — WM_PAINT redraws them completely, double-buffered.
func refresh() {
	st, ok := appRef.state.tryGet()
	if !ok {
		return
	}
	conn := "Odpojeno (server nedostupný)"
	if st.Connected {
		conn = "Připojeno"
	}
	game := "Star Citizen vypnut"
	if st.GameRunning {
		game = "Star Citizen zapnut"
	}
	next := map[string]string{
		"conn":    conn + "  ·  fronta " + itoa(st.QueueLen),
		"game":    game,
		"ship":    "Loď: " + orDash(st.Ship),
		"loc":     "Lokalita: " + orDash(st.Location),
		"event":   "Událost: " + orDash(st.LastEvent),
		"mission": "Aktivní obchod: " + orDash(st.Mission),
		"update":  st.UpdateInfo,
	}
	for key, text := range next {
		if dynText[key] == text {
			continue
		}
		dynText[key] = text
		rc := cardRects[key]
		pInvalidate.Call(mainHwnd, uintptr(unsafe.Pointer(&rc)), 0)
	}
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
	pSelectObject.Call(hdc, brushCore)
	oldPen, _, _ := pSelectObject.Call(hdc, penCore)
	pEllipse.Call(hdc, uintptr(cx-7), uintptr(cy-7), uintptr(cx+7), uintptr(cy+7))
	pSelectObject.Call(hdc, brushSat)
	pEllipse.Call(hdc, uintptr(cx+40), uintptr(cy-26), uintptr(cx+49), uintptr(cy-17))
	pSelectObject.Call(hdc, oldBrush)
	pSelectObject.Call(hdc, oldPen)
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func drawText(hdc uintptr, text string, rc rect, font, color, flags uintptr) {
	pSetBkMode.Call(hdc, 1) // transparent; background already painted
	pSetTextColor.Call(hdc, color)
	oldFont, _, _ := pSelectObject.Call(hdc, font)
	pDrawText.Call(hdc, uintptr(unsafe.Pointer(utf16(text))),
		uintptr(len([]rune(text))), uintptr(unsafe.Pointer(&rc)), flags)
	pSelectObject.Call(hdc, oldFont)
}

// paintWindow redraws the whole client area — background, header,
// cards, headings, settings labels — into an off-screen bitmap
// and blits it. Nothing is left over from the previous frame.
func paintWindow(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
	if hdc == 0 {
		return
	}
	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	w, h := int(rc.Right), int(rc.Bottom)

	memDC, _, _ := pCreateCompatDC.Call(hdc)
	var bmp, oldBmp uintptr
	target := hdc
	if memDC != 0 {
		bmp, _, _ = pCreateCompatBm.Call(hdc, uintptr(w), uintptr(h))
		if bmp != 0 {
			oldBmp, _, _ = pSelectObject.Call(memDC, bmp)
			target = memDC
		}
	}

	paintBackground(hwnd, target)
	drawText(target, "◉ VERSE CONNECT", rect{22, 14, 542, 50},
		fontTitle, colText, dtLeft|dtVCenter|dtSingleLine)
	drawText(target, "INDUSTRIAL COMMAND CENTER · loď, lokalita a obchody z Game.log",
		rect{22, 50, 642, 72}, fontSmall, colMuted, dtLeft|dtVCenter|dtSingleLine)

	for key, card := range cardRects {
		oldBrush, _, _ := pSelectObject.Call(target, brushCard)
		oldPen, _, _ := pSelectObject.Call(target, penBorder)
		pRoundRect.Call(target, uintptr(card.Left), uintptr(card.Top),
			uintptr(card.Right), uintptr(card.Bottom), 10, 10)
		pSelectObject.Call(target, oldBrush)
		pSelectObject.Call(target, oldPen)
		textRc := rect{card.Left + 12, card.Top, card.Right - 8, card.Bottom}
		drawText(target, dynText[key], textRc,
			fontNormal, colText, dtLeft|dtVCenter|dtSingleLine|dtEllipsis)
	}

	drawText(target, "AKTUALIZACE · verze "+client.Version,
		rect{22, 282, 522, 304}, fontButton, colMuted,
		dtLeft|dtVCenter|dtSingleLine)

	if showSet {
		for _, l := range setLabels {
			drawText(target, l.text, rect{22, l.y, 762, l.y + 20},
				fontSmall, colMuted, dtLeft|dtVCenter|dtSingleLine)
		}
	}

	if target == memDC {
		pBitBlt.Call(hdc, 0, 0, uintptr(w), uintptr(h), memDC, 0, 0, srcCopy)
		pSelectObject.Call(memDC, oldBmp)
		pDeleteObject.Call(bmp)
		pDeleteDC.Call(memDC)
	}
	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

// drawButton paints owner-drawn buttons and the checkbox in the
// same dark style; native buttons would stay light grey. All
// brushes/pens are cached in initTheme — no GDI allocation here.
func drawButton(di *drawItem) {
	hdc := di.HDC
	rc := di.RcItem
	pressed := di.State&odsSelected != 0
	isCheck := di.CtlID == 8
	brush := brushBtn
	if buttonPrim[di.HwndItem] {
		brush = brushPrim
	}
	if pressed {
		brush = brushBtnHot
	}
	if isCheck {
		brush = brushCard
	}
	// Fill the corners outside the rounded rect first so a
	// repaint never leaves remnants of the previous state.
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), brushBg)
	oldBrush, _, _ := pSelectObject.Call(hdc, brush)
	oldPen, _, _ := pSelectObject.Call(hdc, penBorder)
	pRoundRect.Call(hdc, uintptr(rc.Left), uintptr(rc.Top),
		uintptr(rc.Right), uintptr(rc.Bottom), 12, 12)
	pSelectObject.Call(hdc, oldBrush)
	pSelectObject.Call(hdc, oldPen)

	text := buttonText[di.HwndItem]
	if isCheck {
		// Checkbox square with a green tick when enabled.
		box := rect{rc.Left + 12, rc.Top + 8, rc.Left + 32, rc.Bottom - 8}
		ob, _, _ := pSelectObject.Call(hdc, brushEdit)
		op, _, _ := pSelectObject.Call(hdc, penAccent)
		pRoundRect.Call(hdc, uintptr(box.Left), uintptr(box.Top),
			uintptr(box.Right), uintptr(box.Bottom), 5, 5)
		if autoChecked {
			prevPen, _, _ := pSelectObject.Call(hdc, penTick)
			pMoveTo.Call(hdc, uintptr(box.Left+4), uintptr(box.Top+10), 0)
			pLineTo.Call(hdc, uintptr(box.Left+8), uintptr(box.Bottom-5))
			pLineTo.Call(hdc, uintptr(box.Right-3), uintptr(box.Top+4))
			pSelectObject.Call(hdc, prevPen)
		}
		pSelectObject.Call(hdc, ob)
		pSelectObject.Call(hdc, op)
		textRc := rect{rc.Left + 42, rc.Top, rc.Right - 6, rc.Bottom}
		drawText(hdc, text, textRc, fontButton, colText,
			dtLeft|dtVCenter|dtSingleLine)
	} else {
		drawText(hdc, text, rc, fontButton, colText,
			dtCenter|dtVCenter|dtSingleLine)
	}
}

// handleCommand runs in the message loop, outside the wndProc
// callback, so ShowWindow/SetWindowPos/GetWindowText here cannot
// synchronously re-enter wndProc and wedge it. Anything slow
// (network, signing, saving) still goes to a goroutine.
func handleCommand(id uintptr) {
	switch id {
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
			pSetWindowPos.Call(mainHwnd, 0, 0, 0, 800, 756, 0x0002|0x0004|0x0010) // NOMOVE|NOZORDER|NOACTIVATE
		} else {
			buttonText[btnToggle] = "Nastavení"
			pSetWindowPos.Call(mainHwnd, 0, 0, 0, 800, 506, 0x0002|0x0004|0x0010)
		}
		pInvalidate.Call(btnToggle, 0, 0)
		pInvalidate.Call(mainHwnd, 0, 0)
	case 4: // Otevřít VERSE
		if serverURL != "" {
			go exec.Command("rundll32", "url.dll,FileProtocolHandler", serverURL).Start()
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
		pSetText.Call(edits["token"], uintptr(unsafe.Pointer(utf16(""))))
		serverURL = strings.TrimSpace(server)
		go appRef.saveSettings(server, logPath, token, autoChecked)
	case 8: // Automatická instalace checkbox
		autoChecked = !autoChecked
		pInvalidate.Call(edits["auto"], 0, 0)
	}
}

// wndProc only paints and defers. It must never block, never
// take a lock and never call anything that can synchronously
// send this window another message.
func wndProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmEraseBg:
		return 1 // WM_PAINT covers the whole client area
	case wmPaint:
		paintWindow(hwnd)
		return 0
	case wmSize:
		pInvalidate.Call(hwnd, 0, 0)
		return 0
	case wmDrawItem:
		var p unsafe.Pointer
		*(*uintptr)(unsafe.Pointer(&p)) = lParam
		drawButton((*drawItem)(p))
		return 1
	case wmCtlColor + 1: // EDIT: opaque background, or typed text piles up
		pSetBkMode.Call(wParam, 2) // OPAQUE
		pSetBkColor.Call(wParam, colEdit)
		pSetTextColor.Call(wParam, colText)
		return brushEdit
	case wmDestroy:
		pPostQuit.Call(0)
		return 0
	case wmTimer:
		return 0 // handled in the message loop
	case wmCommand:
		pPostMessage.Call(hwnd, wmAppCommand, wParam&0xffff, 0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return r
}

func runUI(app *App) {
	appRef = app
	cfg := app.getCfg()
	autoChecked = cfg.AutoUpdateEnabled()
	serverURL = cfg.ServerURL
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

	button := func(text string, x, y, w, id int, primary bool) uintptr {
		b := control("BUTTON", text, bsOwnerDraw|wsTabStop, x, y, w, 38, hwnd, uintptr(id))
		buttonText[b] = text
		buttonPrim[b] = primary
		return b
	}

	button("Zkontrolovat aktualizace", 20, 358, 238, 1, false)
	button("Nainstalovat", 268, 358, 150, 2, true)
	edits["auto"] = button("Automatická instalace", 428, 358, 338, 8, false)

	btnToggle = button("Nastavení", 20, 406, 170, 3, false)
	button("Otevřít VERSE", 200, 406, 170, 4, false)
	button("Podepsat release ZIP", 380, 406, 206, 5, false)
	button("Výsledek updatu", 596, 406, 170, 6, false)

	y := 460
	addSetting := func(label, key, value string) {
		setLabels = append(setLabels, settingLabel{label, int32(y)})
		y += 24
		e := control("EDIT", value, wsBorder|wsTabStop|esAutoHScroll,
			20, y, 746, 34, hwnd, 0)
		edits[key] = e
		settingsH = append(settingsH, e)
		y += 44
	}
	addSetting("Adresa VERSE serveru", "server", cfg.ServerURL)
	addSetting("Cesta k Game.log", "log", cfg.GameLog)
	addSetting("Token z VERSE /connect/ (jen při párování)", "token", "")
	save := button("Uložit / spárovat", 20, y, 200, 7, true)
	settingsH = append(settingsH, save)
	for _, h := range settingsH {
		pShowWindow.Call(h, swHide)
	}

	refresh()
	pInvalidate.Call(hwnd, 0, 0)
	pSetTimer.Call(hwnd, 1, 1000, 0)
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if r == 0 || r == ^uintptr(0) { // WM_QUIT or error (-1)
			break
		}
		markUIAlive()
		// Actions run here, outside the wndProc callback.
		if m.Message == wmTimer {
			refresh()
			continue
		}
		if m.Message == wmAppCommand {
			handleCommand(m.WParam)
			continue
		}
		pTranslate.Call(uintptr(unsafe.Pointer(&m)))
		pDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}
