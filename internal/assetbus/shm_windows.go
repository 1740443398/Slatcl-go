//go:build windows

package assetbus

import (
	"syscall"
	"unsafe"
)

var (
	k32                   = syscall.NewLazyDLL("kernel32.dll")
	procCreateFileMapping = k32.NewProc("CreateFileMappingW")
	procMapViewOfFile     = k32.NewProc("MapViewOfFile")
	procUnmapViewOfFile   = k32.NewProc("UnmapViewOfFile")
)

const (
	pageReadWrite    = 0x04
	fileMapReadWrite = 0x000F001F
)

// allocShared 申请一块页面文件支撑的共享内存。
// CreateFileMappingW 第一个参数传 INVALID_HANDLE_VALUE 表示用系统分页文件，
// 不落磁盘；随后 MapViewOfFile 拿到同一块物理页的视图，读写零额外拷贝。
func allocShared(n int) ([]byte, func(), error) {
	if n <= 0 {
		return nil, func() {}, nil
	}
	h, _, err := procCreateFileMapping.Call(
		^uintptr(0), // INVALID_HANDLE_VALUE
		0,
		pageReadWrite,
		uintptr(uint64(n)>>32),
		uintptr(uint64(n)&0xFFFFFFFF),
		0,
	)
	if h == 0 || h == ^uintptr(0) {
		return nil, nil, err
	}
	ptr, _, merr := procMapViewOfFile.Call(h, fileMapReadWrite, 0, 0, uintptr(n))
	if ptr == 0 {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return nil, nil, merr
	}
	buf := unsafe.Slice((*byte)(unsafe.Pointer(ptr)), n)
	release := func() {
		_, _, _ = procUnmapViewOfFile.Call(ptr)
		_ = syscall.CloseHandle(syscall.Handle(h))
	}
	return buf, release, nil
}
