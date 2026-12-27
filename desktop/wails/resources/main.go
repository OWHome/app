// Build the Win32 resources on the build host, without a Windows SDK.
package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"log"
	"os"
	"unicode/utf16"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func main() {
	file, err := os.Open("icon.png")
	check(err)
	img, err := png.Decode(file)
	check(err)
	file.Close()
	icon, err := winres.NewIconFromResizedImage(img, []int{256, 64, 48, 32, 24, 16})
	check(err)
	var resources winres.ResourceSet
	// Wails loads the title bar icon by winc.AppIconID (3).
	check(resources.SetIcon(winres.ID(3), icon))
	resources.SetManifest(winres.AppManifest{
		Compatibility: winres.Win10AndAbove, ExecutionLevel: winres.AsInvoker,
		DPIAwareness: winres.DPIPerMonitorV2, UseCommonControlsV6: true, LongPathAware: true,
	})
	var info version.Info
	info.SetFileVersion(os.Args[1])
	info.SetProductVersion(os.Args[1])
	check(info.Set(0x409, "ProductName", "OWHome"))
	check(info.Set(0x409, "FileDescription", "OWHome for Windows"))
	resources.SetVersionInfo(info)
	check(resources.Set(winres.RT_DIALOG, winres.ID(101), 0, secretDialog()))
	out, err := os.Create("resources_windows_amd64.syso")
	check(err)
	check(resources.WriteObject(out, winres.ArchAMD64))
	check(out.Close())
}

// Standard DLGTEMPLATE, in dialog units. The native password edit control
// keeps SSH credentials, profile keys and bot tokens out of WebView2.
func secretDialog() []byte {
	var buf bytes.Buffer
	words := func(w ...uint16) { check(binary.Write(&buf, binary.LittleEndian, w)) }
	text := func(s string) { words(utf16.Encode([]rune(s + "\x00"))...) }
	// WS_POPUP | WS_CAPTION | WS_SYSMENU | DS_CENTER | DS_SETFONT | DS_MODALFRAME
	words(0x0840|0x80, 0x80c8, 0, 0, 5, 0, 0, 300, 137, 0, 0)
	text("OWHome")
	words(9)
	text("Segoe UI")
	control := func(id, class, style, x, y, w, h uint16, label string) {
		for buf.Len()%4 != 0 {
			buf.WriteByte(0)
		}
		// WS_CHILD | WS_VISIBLE, plus WS_TABSTOP on interactive controls.
		high := uint16(0x5001)
		if class == 0x82 {
			high = 0x5000
		}
		if class == 0x81 {
			high |= 0x0080
		} // WS_BORDER
		words(style, high, 0, 0, x, y, w, h, id, 0xffff, class)
		text(label)
		words(0)
	}
	control(100, 0x82, 0x80, 10, 8, 280, 53, "")  // SS_NOPREFIX
	control(101, 0x81, 0xa0, 10, 64, 280, 15, "") // ES_PASSWORD | ES_AUTOHSCROLL
	control(102, 0x80, 3, 10, 84, 280, 14, "")    // BS_AUTOCHECKBOX
	control(1, 0x80, 1, 150, 108, 72, 18, "Продолжить")
	control(2, 0x80, 0, 228, 108, 62, 18, "Отмена")
	return buf.Bytes()
}
