package tray

import (
	"runtime"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Собственное всплывающее окно-уведомление у трея (не системный toast).
// Появляется в правом нижнем углу над треем, держится несколько секунд и
// плавно гаснет. Тёмное, в стиле Claude.

var (
	u32 = windows.NewLazySystemDLL("user32.dll")
	g32 = windows.NewLazySystemDLL("gdi32.dll")
	k32 = windows.NewLazySystemDLL("kernel32.dll")

	pRegisterClassEx   = u32.NewProc("RegisterClassExW")
	pCreateWindowEx    = u32.NewProc("CreateWindowExW")
	pDefWindowProc     = u32.NewProc("DefWindowProcW")
	pShowWindow        = u32.NewProc("ShowWindow")
	pUpdateWindow      = u32.NewProc("UpdateWindow")
	pDestroyWindow     = u32.NewProc("DestroyWindow")
	pGetMessage        = u32.NewProc("GetMessageW")
	pTranslateMessage  = u32.NewProc("TranslateMessage")
	pDispatchMessage   = u32.NewProc("DispatchMessageW")
	pSetTimer          = u32.NewProc("SetTimer")
	pKillTimer         = u32.NewProc("KillTimer")
	pSysParamsInfo     = u32.NewProc("SystemParametersInfoW")
	pSetLayeredAttrs   = u32.NewProc("SetLayeredWindowAttributes")
	pBeginPaint        = u32.NewProc("BeginPaint")
	pEndPaint          = u32.NewProc("EndPaint")
	pFillRect          = u32.NewProc("FillRect")
	pDrawText          = u32.NewProc("DrawTextW")
	pGetClientRect     = u32.NewProc("GetClientRect")
	pLoadCursor        = u32.NewProc("LoadCursorW")
	pPostQuitMessage   = u32.NewProc("PostQuitMessage")
	pPostMessage       = u32.NewProc("PostMessageW")

	pCreateSolidBrush = g32.NewProc("CreateSolidBrush")
	pSetBkMode        = g32.NewProc("SetBkMode")
	pSetTextColor     = g32.NewProc("SetTextColor")
	pSelectObject     = g32.NewProc("SelectObject")
	pCreateFont       = g32.NewProc("CreateFontW")
	pDeleteObject     = g32.NewProc("DeleteObject")

	pGetModuleHandle = k32.NewProc("GetModuleHandleW")
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     windows.Handle
	hIcon         windows.Handle
	hCursor       windows.Handle
	hbrBackground windows.Handle
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       windows.Handle
}

type rect struct{ left, top, right, bottom int32 }

type paintStruct struct {
	hdc        windows.Handle
	fErase     int32
	rcPaint    rect
	fRestore   int32
	fIncUpdate int32
	rgbRsvd    [32]byte
}

type msgT struct {
	hwnd    windows.Handle
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	ptX     int32
	ptY     int32
}

const (
	wmDestroy = 0x0002
	wmClose   = 0x0010
	wmPaint   = 0x000F
	wmTimer   = 0x0113

	wsPopup   = 0x80000000
	wsVisible = 0x10000000

	wsExTopmost    = 0x00000008
	wsExToolWindow = 0x00000080
	wsExLayered    = 0x00080000
	wsExNoActivate = 0x08000000

	swShowNoActivate = 4
	lwaAlpha         = 0x02
	spiGetWorkArea   = 0x0030

	dtCenter     = 0x01
	dtVCenter    = 0x04
	dtSingleLine = 0x20
	dtWordBreak  = 0x10
	dtCalcRect   = 0x0400

	bkTransparent = 1
	idcArrow      = 32512

	popupW = 290
	popupH = 70
)

var (
	popupOnce      sync.Once
	popupClassPtr  *uint16
	popupInstance  windows.Handle
	popupWndProc   uintptr
	popupBgBrush   windows.Handle
	popupAccent    windows.Handle
	popupFont      windows.Handle

	popupMu      sync.Mutex
	popupHwnd    uintptr
	popupTextPtr *uint16
	popupAlpha   int32
)

// rgb формирует COLORREF (0x00BBGGRR) из R,G,B.
func rgb(r, g, b uint32) uintptr { return uintptr(r | g<<8 | b<<16) }

func popupInit() {
	popupOnce.Do(func() {
		popupInstance = windows.Handle(callRet(pGetModuleHandle, 0))
		popupClassPtr, _ = windows.UTF16PtrFromString("KladPopupClass")
		popupWndProc = windows.NewCallback(popupProc)
		popupBgBrush = windows.Handle(callRet(pCreateSolidBrush, rgb(0x2a, 0x28, 0x26)))
		popupAccent = windows.Handle(callRet(pCreateSolidBrush, rgb(0xd9, 0x77, 0x57)))
		cursor := callRet3(pLoadCursor, 0, idcArrow)
		popupFont = windows.Handle(makeFont())

		wc := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			lpfnWndProc:   popupWndProc,
			hInstance:     popupInstance,
			hCursor:       windows.Handle(cursor),
			hbrBackground: popupBgBrush,
			lpszClassName: popupClassPtr,
		}
		pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	})
}

func makeFont() uintptr {
	face, _ := windows.UTF16PtrFromString("Segoe UI")
	// CreateFontW(height, width, esc, orient, weight, italic, underline, strikeout,
	//   charset, outPrec, clipPrec, quality, pitch, faceName)
	h, _, _ := pCreateFont.Call(
		^uintptr(16)+1, // -17 ~ высота шрифта
		0, 0, 0,
		400, // FW_NORMAL
		0, 0, 0,
		1,    // DEFAULT_CHARSET
		0, 0, // out/clip precision
		4, // CLEARTYPE_QUALITY
		0,
		uintptr(unsafe.Pointer(face)),
	)
	return h
}

// ShowPopup показывает уведомление в углу у трея. Безопасно вызывать из любой
// горутины; предыдущее окно (если есть) закрывается.
func ShowPopup(text string) {
	popupInit()

	popupMu.Lock()
	old := popupHwnd
	popupTextPtr, _ = windows.UTF16PtrFromString(text)
	popupMu.Unlock()

	if old != 0 {
		pPostMessage.Call(old, wmClose, 0, 0)
	}
	go runPopup()
}

func runPopup() {
	// GUI-окну нужен СВОЙ системный поток: окно и его цикл сообщений должны жить
	// на одном OS-потоке, иначе WM_TIMER не доходит и окно не закроется.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	wa := workArea()
	x := wa.right - popupW - 14
	y := wa.bottom - popupH - 14

	name, _ := windows.UTF16PtrFromString("Klad")
	hwnd, _, _ := pCreateWindowEx.Call(
		wsExTopmost|wsExToolWindow|wsExLayered|wsExNoActivate,
		uintptr(unsafe.Pointer(popupClassPtr)),
		uintptr(unsafe.Pointer(name)),
		wsPopup,
		uintptr(int32(x)), uintptr(int32(y)), popupW, popupH,
		0, 0, uintptr(popupInstance), 0,
	)
	if hwnd == 0 {
		return
	}

	popupMu.Lock()
	popupHwnd = hwnd
	popupAlpha = 235
	popupMu.Unlock()

	pSetLayeredAttrs.Call(hwnd, 0, uintptr(popupAlpha), lwaAlpha)
	pShowWindow.Call(hwnd, swShowNoActivate)
	pUpdateWindow.Call(hwnd)
	pSetTimer.Call(hwnd, 1, 3000, 0) // показать ~3 c, затем гасим

	var m msgT
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}

	popupMu.Lock()
	if popupHwnd == hwnd {
		popupHwnd = 0
	}
	popupMu.Unlock()
}

func popupProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmPaint:
		paintPopup(hwnd)
		return 0
	case wmTimer:
		if wParam == 1 {
			pKillTimer.Call(hwnd, 1)
			pSetTimer.Call(hwnd, 2, 35, 0) // запускаем плавное угасание
		} else {
			popupMu.Lock()
			popupAlpha -= 22
			a := popupAlpha
			popupMu.Unlock()
			if a <= 0 {
				pDestroyWindow.Call(hwnd)
			} else {
				pSetLayeredAttrs.Call(hwnd, 0, uintptr(a), lwaAlpha)
			}
		}
		return 0
	case wmClose:
		pDestroyWindow.Call(hwnd)
		return 0
	case wmDestroy:
		pPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return r
}

func paintPopup(hwnd uintptr) {
	var ps paintStruct
	hdc, _, _ := pBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))

	var rc rect
	pGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))

	// фон
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&rc)), uintptr(popupBgBrush))
	// акцентная полоса слева
	bar := rect{left: rc.left, top: rc.top, right: rc.left + 5, bottom: rc.bottom}
	pFillRect.Call(hdc, uintptr(unsafe.Pointer(&bar)), uintptr(popupAccent))

	// текст
	pSetBkMode.Call(hdc, bkTransparent)
	pSetTextColor.Call(hdc, rgb(0xec, 0xe9, 0xe3))
	pSelectObject.Call(hdc, uintptr(popupFont))

	popupMu.Lock()
	txt := popupTextPtr
	popupMu.Unlock()
	if txt == nil {
		pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return
	}

	// Симметричные поля -> текст по центру по горизонтали (DT_CENTER).
	const margin = 14
	left := rc.left + margin
	right := rc.right - margin

	// Сначала меряем высоту текста при заданной ширине, затем центрируем по вертикали
	// вручную (DT_VCENTER не работает с переносом по словам).
	calc := rect{left: left, top: 0, right: right, bottom: 0}
	pDrawText.Call(hdc, uintptr(unsafe.Pointer(txt)), ^uintptr(0),
		uintptr(unsafe.Pointer(&calc)), dtCalcRect|dtCenter|dtWordBreak)
	textH := calc.bottom - calc.top
	clientH := rc.bottom - rc.top
	top := rc.top + (clientH-textH)/2
	if top < rc.top {
		top = rc.top
	}

	tr := rect{left: left, top: top, right: right, bottom: top + textH}
	pDrawText.Call(hdc, uintptr(unsafe.Pointer(txt)), ^uintptr(0),
		uintptr(unsafe.Pointer(&tr)), dtCenter|dtWordBreak)

	pEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
}

func workArea() rect {
	var r rect
	pSysParamsInfo.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&r)), 0)
	if r.right == 0 { // фолбэк, если не получилось
		r = rect{0, 0, 1280, 720}
	}
	return r
}

func callRet(p *windows.LazyProc, a uintptr) uintptr {
	r, _, _ := p.Call(a)
	return r
}

func callRet3(p *windows.LazyProc, a, b uintptr) uintptr {
	r, _, _ := p.Call(a, b)
	return r
}
