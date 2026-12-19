//go:build !windows

package system

type TrayCallbacks struct {
	OnOpen      func()
	OnPauseAll  func()
	OnResumeAll func()
	OnExit      func()
}

func StartTray(iconData []byte, cb TrayCallbacks) func() {
	return func() {}
}

func UpdateTrayHUD(active int, downBps float64) {}
