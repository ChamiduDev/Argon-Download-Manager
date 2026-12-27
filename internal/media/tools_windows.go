//go:build windows

package media

import (
	"os/exec"
	"syscall"
)

func ytdlpBinaryName() string {
	return "yt-dlp.exe"
}

func ytdlpReleaseAssetName() string {
	return "yt-dlp.exe"
}

func configureHiddenCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
