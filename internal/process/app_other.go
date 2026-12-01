//go:build !darwin

package process

func appExecutablePath(_ PID, executablePath string) string {
	return executablePath
}
