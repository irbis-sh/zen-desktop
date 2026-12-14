package app

import "github.com/wailsapp/wails/v3/pkg/application"

func setWindowsOptions(options *application.Options) {
	const wmEndSession = 0x0016
	options.Windows.WndProcInterceptor = func(_ uintptr, msg uint32, wParam, _ uintptr) (uintptr, bool) {
		// Wails calls Quit on WM_ENDSESSION even when Windows cancels the session end.
		return 0, msg == wmEndSession && wParam == 0
	}
}
