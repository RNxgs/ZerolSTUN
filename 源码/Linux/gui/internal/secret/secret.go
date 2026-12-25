package secret

import (
	"encoding/base64"
	"errors"
	"strings"
)

const prefix = "enc:v1:"

// IsEncrypted 判断配置值是否为密文。
func IsEncrypted(value string) bool {
	return strings.HasPrefix(value, prefix)
}

// Encrypt 把明文加密为配置中保存的密文（enc:v1:base64(DPAPI 密文)）；空值或已是密文时原样返回。
func Encrypt(plain string) (string, error) {
	if plain == "" || IsEncrypted(plain) {
		return plain, nil
	}
	raw, err := protect([]byte(plain))
	if err != nil {
		return "", err
	}
	return prefix + base64.StdEncoding.EncodeToString(raw), nil
}

// Decrypt 解密配置值；空值或旧版明文配置原样返回。
func Decrypt(value string) (string, error) {
	if value == "" || !IsEncrypted(value) {
		return value, nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, prefix))
	if err != nil {
		return "", errors.New("密文格式无效")
	}
	plain, err := unprotect(raw)
	if err != nil {
		return "", err
	}
	return string(plain), nil
}
