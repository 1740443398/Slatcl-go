//go:build !windows

package assetbus

func allocShared(n int) ([]byte, func(), error) {
	return make([]byte, n), func() {}, nil
}
