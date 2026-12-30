//go:build windows

package instance

import "syscall"

// asfwAny is ASFW_ANY: any process may take the foreground.
const asfwAny = ^uintptr(0)

var procAllowSetForegroundWindow = syscall.NewLazyDLL("user32.dll").NewProc("AllowSetForegroundWindow")

// YieldForeground lets a copy of KeyLint that is already running bring its
// window to the front for this start. Windows gives that right to the process
// the user just started, which is this one; the running copy would only blink
// in the taskbar. The right lapses with the user's next input.
//
// Call it before application.New, which ends this process if it is the second.
func YieldForeground() { procAllowSetForegroundWindow.Call(asfwAny) }
