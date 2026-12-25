//go:build windows

package secret

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

const cryptProtectUIForbidden = 0x01

var (
	crypt32                  = syscall.NewLazyDLL("crypt32.dll")
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procCryptProtectData     = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData   = crypt32.NewProc("CryptUnprotectData")
	procLocalFree            = kernel32.NewProc("LocalFree")
	dpapiEntropy             = []byte("ZerolSTUN.config.v1")
)

type dataBlob struct {
	cbData uint32
	pbData *byte
}

func blobFrom(b []byte) (dataBlob, func()) {
	if len(b) == 0 {
		return dataBlob{}, func() {}
	}
	p := &b[0]
	return dataBlob{cbData: uint32(len(b)), pbData: p}, func() { runtime.KeepAlive(b) }
}

// protect 使用当前 Windows 用户的 DPAPI 作用域加密（其他用户/其他电脑无法解密）。
func protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	in, keepIn := blobFrom(plain)
	ent, keepEnt := blobFrom(dpapiEntropy)
	defer keepIn()
	defer keepEnt()
	var out dataBlob
	r1, _, callErr := procCryptProtectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		uintptr(unsafe.Pointer(&ent)),
		0,
		0,
		uintptr(cryptProtectUIForbidden),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(plain)
	runtime.KeepAlive(dpapiEntropy)
	if r1 == 0 {
		return nil, fmt.Errorf("DPAPI 加密失败：%v", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	if out.cbData == 0 || out.pbData == nil {
		return nil, fmt.Errorf("DPAPI 加密返回空数据")
	}
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, int(out.cbData)))
	return res, nil
}

// unprotect 使用当前 Windows 用户的 DPAPI 作用域解密。
func unprotect(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return nil, nil
	}
	in, keepIn := blobFrom(cipher)
	ent, keepEnt := blobFrom(dpapiEntropy)
	defer keepIn()
	defer keepEnt()
	var out dataBlob
	r1, _, callErr := procCryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&in)),
		0,
		uintptr(unsafe.Pointer(&ent)),
		0,
		0,
		uintptr(cryptProtectUIForbidden),
		uintptr(unsafe.Pointer(&out)),
	)
	runtime.KeepAlive(cipher)
	runtime.KeepAlive(dpapiEntropy)
	if r1 == 0 {
		return nil, fmt.Errorf("DPAPI 解密失败（可能不是当前 Windows 用户加密的数据）：%v", callErr)
	}
	defer procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData)))
	if out.cbData == 0 || out.pbData == nil {
		return []byte{}, nil
	}
	res := make([]byte, out.cbData)
	copy(res, unsafe.Slice(out.pbData, int(out.cbData)))
	return res, nil
}
