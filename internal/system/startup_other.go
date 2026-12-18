//go:build !windows

package system

func IsLaunchAtStartup() (bool, error) {
	return false, nil
}

func SetLaunchAtStartup(enabled bool) error {
	return nil
}
