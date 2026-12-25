//go:build !windows

package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLocalKeyDefaultLocationAndRoundTrip(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", "")
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	enc, err := Encrypt("local-secret")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	keyFile := filepath.Join(cfgDir, "zerolstun", "secret.key")
	info, err := os.Stat(keyFile)
	if err != nil {
		t.Fatalf("default key file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	got, err := Decrypt(enc)
	if err != nil || got != "local-secret" {
		t.Fatalf("Decrypt = %q, %v", got, err)
	}
	// 换一把本机密钥后，旧密文必须解密失败。
	if err := os.WriteFile(keyFile, make([]byte, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Decrypt(enc); err == nil {
		t.Fatal("expected decrypt with a different local key to fail")
	}
}

func TestForeignCiphertextRejected(t *testing.T) {
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", filepath.Join(t.TempDir(), "secret.key"))
	// 模拟 Windows DPAPI 密文（不是 ZSA1 本机密文）。
	if _, err := Decrypt("enc:v1:AQAAAAAAAADQjJ3fAgAAAAEAAAA="); err == nil {
		t.Fatal("expected foreign ciphertext to be rejected")
	}
}

func TestLinuxKeyFilePermissions(t *testing.T) {
	keyFile := filepath.Join(t.TempDir(), "secret.key")
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", keyFile)
	if _, err := Encrypt("secret-value"); err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	info, err := os.Stat(keyFile)
	if err != nil {
		t.Fatalf("key file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key file mode = %o, want 600", info.Mode().Perm())
	}
}
