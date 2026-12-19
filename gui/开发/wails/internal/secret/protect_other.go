//go:build !windows

package secret

import "errors"

func protect([]byte) ([]byte, error) {
	return nil, errors.New("当前系统不支持 Windows DPAPI 加密")
}

func unprotect([]byte) ([]byte, error) {
	return nil, errors.New("当前系统不支持 Windows DPAPI 加密")
}
