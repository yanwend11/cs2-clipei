//go:build windows

package main

// Fotografia da janela do app no Windows, só com syscalls do
// user32/gdi32 (sem dependência nova): PrintWindow com
// PW_RENDERFULLCONTENT captura inclusive o conteúdo do WebView2
// (Chromium), mesmo com outra janela por cima. Se vier tudo preto
// (driver/compositor teimoso), cai para BitBlt da tela na posição
// da janela — nesse caso a janela precisa estar visível na frente,
// que é o caso durante o modo captura.

import (
	"fmt"
	"image"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procEnumWindows              = user32.NewProc("EnumWindows")
	procIsWindowVisible          = user32.NewProc("IsWindowVisible")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procGetWindowTextW           = user32.NewProc("GetWindowTextW")
	procGetClientRect            = user32.NewProc("GetClientRect")
	procClientToScreen           = user32.NewProc("ClientToScreen")
	procGetDC                    = user32.NewProc("GetDC")
	procReleaseDC                = user32.NewProc("ReleaseDC")
	procPrintWindow              = user32.NewProc("PrintWindow")

	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procGetDIBits              = gdi32.NewProc("GetDIBits")

	procGetCurrentProcessId = kernel32.NewProc("GetCurrentProcessId")
)

type winRect struct{ Left, Top, Right, Bottom int32 }
type winPoint struct{ X, Y int32 }

type bitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

const (
	pwClientOnly        = 0x00000001
	pwRenderFullContent = 0x00000002
	srccopy             = 0x00CC0020
	dibRGBColors        = 0
)

// findAppWindow acha a janela principal do próprio processo pelo
// título ("cs2-clipei", definido no main.go).
func findAppWindow() (uintptr, error) {
	pid, _, _ := procGetCurrentProcessId.Call()
	var found uintptr
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		visible, _, _ := procIsWindowVisible.Call(hwnd)
		if visible == 0 {
			return 1
		}
		var wpid uint32
		procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&wpid)))
		if uintptr(wpid) != pid {
			return 1
		}
		buf := make([]uint16, 256)
		n, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 && syscall.UTF16ToString(buf[:n]) == "cs2-clipei" {
			found = hwnd
			return 0
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	if found == 0 {
		return 0, fmt.Errorf("janela do cs2-clipei não encontrada para capturar")
	}
	return found, nil
}

func captureAppWindow() (image.Image, error) {
	hwnd, err := findAppWindow()
	if err != nil {
		return nil, err
	}
	var rect winRect
	if r, _, _ := procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect))); r == 0 {
		return nil, fmt.Errorf("não consegui medir a janela do app")
	}
	w := int(rect.Right - rect.Left)
	h := int(rect.Bottom - rect.Top)
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("janela do app com tamanho inválido (%d×%d)", w, h)
	}

	windowDC, _, _ := procGetDC.Call(hwnd)
	if windowDC == 0 {
		return nil, fmt.Errorf("não consegui acessar a janela do app para capturar")
	}
	defer procReleaseDC.Call(hwnd, windowDC)

	memDC, _, _ := procCreateCompatibleDC.Call(windowDC)
	if memDC == 0 {
		return nil, fmt.Errorf("não consegui criar o contexto de captura")
	}
	defer procDeleteDC.Call(memDC)

	bitmap, _, _ := procCreateCompatibleBitmap.Call(windowDC, uintptr(w), uintptr(h))
	if bitmap == 0 {
		return nil, fmt.Errorf("não consegui criar a imagem de captura")
	}
	defer procDeleteObject.Call(bitmap)
	old, _, _ := procSelectObject.Call(memDC, bitmap)
	defer procSelectObject.Call(memDC, old)

	// 1ª tentativa: PrintWindow (funciona mesmo com janela atrás).
	ok, _, _ := procPrintWindow.Call(hwnd, memDC, pwClientOnly|pwRenderFullContent)
	img, err := dibToImage(memDC, bitmap, w, h)
	if err != nil {
		return nil, err
	}
	if ok != 0 && !isMostlyBlack(img) {
		return img, nil
	}

	// Fallback: BitBlt da tela na posição da área cliente.
	origin := winPoint{X: rect.Left, Y: rect.Top}
	if r, _, _ := procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&origin))); r == 0 {
		return img, nil // devolve o que o PrintWindow deu
	}
	screenDC, _, _ := procGetDC.Call(0)
	if screenDC == 0 {
		return img, nil
	}
	defer procReleaseDC.Call(0, screenDC)
	if r, _, _ := procBitBlt.Call(memDC, 0, 0, uintptr(w), uintptr(h),
		screenDC, uintptr(origin.X), uintptr(origin.Y), srccopy); r == 0 {
		return img, nil
	}
	return dibToImage(memDC, bitmap, w, h)
}

func dibToImage(memDC, bitmap uintptr, w, h int) (*image.RGBA, error) {
	header := bitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:    int32(w),
		Height:   -int32(h), // top-down
		Planes:   1,
		BitCount: 32,
	}
	pixels := make([]byte, w*h*4)
	r, _, _ := procGetDIBits.Call(memDC, bitmap, 0, uintptr(h),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&header)), dibRGBColors)
	if r == 0 {
		return nil, fmt.Errorf("não consegui ler os pixels da captura")
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		// BGRA -> RGBA, alfa cheio (a janela é opaca).
		img.Pix[i*4+0] = pixels[i*4+2]
		img.Pix[i*4+1] = pixels[i*4+1]
		img.Pix[i*4+2] = pixels[i*4+0]
		img.Pix[i*4+3] = 0xff
	}
	return img, nil
}

// isMostlyBlack detecta o PrintWindow que "funcionou" mas entregou
// preto (acontece com alguns compositores/GPUs).
func isMostlyBlack(img *image.RGBA) bool {
	b := img.Bounds()
	step := 16
	total, dark := 0, 0
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			i := img.PixOffset(x, y)
			total++
			if img.Pix[i] < 8 && img.Pix[i+1] < 8 && img.Pix[i+2] < 8 {
				dark++
			}
		}
	}
	return total > 0 && dark*100/total >= 98
}
