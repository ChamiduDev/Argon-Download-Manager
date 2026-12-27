//go:build !windows

package media

import "os/exec"

func ytdlpBinaryName() string {
	return "yt-dlp"
}

func ytdlpReleaseAssetName() string {
	return "yt-dlp_linux"
}

func configureHiddenCmd(_ *exec.Cmd) {}
