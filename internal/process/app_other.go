//go:build !darwin

package process

func appOf(info Info) Info {
	return info
}
