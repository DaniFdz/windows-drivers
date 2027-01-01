//go:build windows

package ui

import (
	"image"
	"image/png"
	"os"
	"unsafe"
)

// takeSnapshot renders the window into an offscreen bitmap using the same
// paint code the window uses on screen (the interface is fully custom drawn,
// there are no native child controls) and writes a PNG. It works in
// non-interactive sessions where PrintWindow cannot capture the window, which
// makes it useful as a visual regression check.
func (a *app) takeSnapshot(path string) error {
	W, H := a.W, a.H
	if W <= 0 || H <= 0 {
		return nil
	}
	screenDC, _, _ := pGetDC.Call(a.hwnd)
	if screenDC == 0 {
		return nil
	}
	defer pReleaseDC.Call(a.hwnd, screenDC)

	bi := bitmapInfo{}
	bi.Header.Size = uint32(unsafe.Sizeof(bitmapInfoHeader{}))
	bi.Header.Width = int32(W)
	bi.Header.Height = -int32(H) // top-down
	bi.Header.Planes = 1
	bi.Header.BitCount = 32
	bi.Header.Compression = 0 // BI_RGB

	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(screenDC, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil
	}
	defer pDeleteObject.Call(bmp)
	mem, _, _ := pCreateCompatibleDC.Call(screenDC)
	if mem == 0 {
		return nil
	}
	defer pDeleteDC.Call(mem)
	old, _, _ := pSelectObject.Call(mem, bmp)
	defer pSelectObject.Call(mem, old)

	// Ask the window to print itself into the memory DC.
	pSendMessageW.Call(a.hwnd, wmPrint, mem, prfClient|prfChildren|prfErase|prfNonClient)

	pix := unsafe.Slice((*byte)(bits), W*H*4)
	img := image.NewNRGBA(image.Rect(0, 0, W, H))
	for i := 0; i < W*H; i++ {
		b, g, r := pix[i*4], pix[i*4+1], pix[i*4+2]
		img.Pix[i*4] = r
		img.Pix[i*4+1] = g
		img.Pix[i*4+2] = b
		img.Pix[i*4+3] = 255
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
