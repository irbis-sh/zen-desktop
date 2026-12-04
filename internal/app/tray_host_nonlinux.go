//go:build !linux

package app

func (*desktop) watchTrayHost() func() bool {
	return func() bool { return true }
}
