//go:build !windows

package secret

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Linux 等非 Windows 平台没有当前用户绑定的 DPAPI，改用本机随机密钥做 AES-256-GCM。
// 密钥文件默认在 $XDG_CONFIG_HOME/zerolstun/secret.key（通常 ~/.config/zerolstun/secret.key），权限 0600；
// 密文仍以 enc:v1: 保存，载荷开头 ZSA1 用于和 Windows DPAPI 密文区分。
var localSecretMagic = []byte("ZSA1")
var localSecretAAD = []byte("zerolstun-secret-v1")

func localKeyPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv("ZEROLSTUN_SECRET_KEY_FILE")); p != "" {
		return p, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "zerolstun", "secret.key"), nil
}

func loadLocalKey(create bool) ([]byte, error) {
	path, err := localKeyPath()
	if err != nil {
		return nil, fmt.Errorf("无法确定密钥文件位置：%w", err)
	}
	key, rerr := os.ReadFile(path)
	if rerr == nil {
		if len(key) != 32 {
			return nil, errors.New("本机密钥文件格式无效")
		}
		if info, serr := os.Stat(path); serr == nil && info.Mode().Perm()&0o077 != 0 {
			if cerr := os.Chmod(path, 0o600); cerr != nil {
				return nil, errors.New("本机密钥文件权限过宽且无法收紧为 0600")
			}
		}
		return key, nil
	}
	if !os.IsNotExist(rerr) {
		return nil, rerr
	}
	if !create {
		return nil, errors.New("本机密钥文件不存在，无法解密（可能来自 Windows 或其他电脑）")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	key = make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		if os.IsExist(err) {
			// 另一个实例刚创建好：重读一次。
			existing, rerr2 := os.ReadFile(path)
			if rerr2 == nil && len(existing) == 32 {
				return existing, nil
			}
		}
		return nil, err
	}
	if _, werr := f.Write(key); werr != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return nil, werr
	}
	if cerr := f.Close(); cerr != nil {
		return nil, cerr
	}
	return key, nil
}

func protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return nil, nil
	}
	key, err := loadLocalKey(true)
	if err != nil {
		return nil, fmt.Errorf("Linux 本机加密初始化失败：%w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out := make([]byte, 0, len(localSecretMagic)+len(nonce)+len(plain)+gcm.Overhead())
	out = append(out, localSecretMagic...)
	out = append(out, nonce...)
	out = gcm.Seal(out, nonce, plain, localSecretAAD)
	return out, nil
}

func unprotect(cipherText []byte) ([]byte, error) {
	if len(cipherText) == 0 {
		return nil, nil
	}
	if !bytes.HasPrefix(cipherText, localSecretMagic) {
		return nil, errors.New("不是本机加密的凭证（Windows DPAPI 密文无法在 Linux 上解密，请重新填写）")
	}
	key, err := loadLocalKey(false)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	rest := cipherText[len(localSecretMagic):]
	if len(rest) < gcm.NonceSize() {
		return nil, errors.New("密文格式无效")
	}
	nonce, sealed := rest[:gcm.NonceSize()], rest[gcm.NonceSize():]
	plain, err := gcm.Open(nil, nonce, sealed, localSecretAAD)
	if err != nil {
		return nil, errors.New("密文校验失败（密钥不匹配或数据已损坏）")
	}
	return plain, nil
}
