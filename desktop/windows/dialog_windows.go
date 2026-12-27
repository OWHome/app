package main

import (
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32         = windows.NewLazySystemDLL("user32.dll")
	findWindow     = user32.NewProc("FindWindowW")
	dialogBox      = user32.NewProc("DialogBoxParamW")
	endDialog      = user32.NewProc("EndDialog")
	setText        = user32.NewProc("SetDlgItemTextW")
	getText        = user32.NewProc("GetDlgItemTextW")
	getItem        = user32.NewProc("GetDlgItem")
	isChecked      = user32.NewProc("IsDlgButtonChecked")
	showWindow     = user32.NewProc("ShowWindow")
	dialogCallback = windows.NewCallback(dialogProc)
)

func wide(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

func owner() windows.HWND {
	h, _, _ := findWindow.Call(uintptr(unsafe.Pointer(wide(windowClass))), 0)
	var pid uint32
	windows.GetWindowThreadProcessId(windows.HWND(h), &pid)
	if pid != windows.GetCurrentProcessId() {
		return 0
	}
	return windows.HWND(h)
}

func confirm(message string) bool {
	answer, err := windows.MessageBox(owner(), wide(message), wide("OWHome"), windows.MB_YESNO|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2)
	return err == nil && answer == 6
}

func notice(message string) {
	windows.MessageBox(owner(), wide(message), wide("OWHome"), windows.MB_OK|windows.MB_ICONINFORMATION)
}

// Send serialises all prompts. Use a single callback for the application lifetime.
var input struct {
	message, option, value string
	checked                bool
}

func secret(message, option string) (string, bool) {
	var module windows.Handle
	if windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module) != nil {
		return "", false
	}
	input.message, input.option = message, option
	answer, _, _ := dialogBox.Call(uintptr(module), 101, uintptr(owner()), dialogCallback, 0)
	value, checked := input.value, input.checked
	input.message, input.option, input.value, input.checked = "", "", "", false
	if answer != 1 {
		return "", false
	}
	return value, checked
}

func dialogProc(hwnd, msg, wparam, _ uintptr) uintptr {
	switch msg {
	case 0x110: // WM_INITDIALOG
		setText.Call(hwnd, 100, uintptr(unsafe.Pointer(wide(input.message))))
		if input.option == "" {
			item, _, _ := getItem.Call(hwnd, 102)
			showWindow.Call(item, 0)
		} else {
			setText.Call(hwnd, 102, uintptr(unsafe.Pointer(wide(input.option))))
		}
		return 1
	case 0x111: // WM_COMMAND
		switch uint16(wparam) {
		case 1:
			var buf [4098]uint16
			n, _, _ := getText.Call(hwnd, 101, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
			if n > 0 && n < 4097 {
				input.value = windows.UTF16ToString(buf[:n])
			}
			clear(buf[:])
			runtime.KeepAlive(&buf)
			state, _, _ := isChecked.Call(hwnd, 102)
			input.checked = state == 1
			endDialog.Call(hwnd, 1)
			return 1
		case 2:
			endDialog.Call(hwnd, 2)
			return 1
		}
	case 0x10: // WM_CLOSE
		endDialog.Call(hwnd, 2)
		return 1
	}
	return 0
}
