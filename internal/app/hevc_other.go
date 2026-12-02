//go:build !windows

package app

func hevcMFTInstalled() bool {
	return false
}
