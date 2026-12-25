package secret

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", filepath.Join(t.TempDir(), "secret.key"))
	const plain = "cf-secret-token-1234567890"
	enc, err := Encrypt(plain)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if !strings.HasPrefix(enc, "enc:v1:") {
		t.Fatalf("missing prefix: %q", enc)
	}
	if strings.Contains(enc, plain) {
		t.Fatalf("ciphertext contains plaintext: %q", enc)
	}
	got, err := Decrypt(enc)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if got != plain {
		t.Fatalf("roundtrip mismatch: %q", got)
	}
	// 空值、旧版明文原样返回，方便兼容已有配置。
	if v, err := Encrypt(""); err != nil || v != "" {
		t.Fatalf("empty Encrypt = %q, %v", v, err)
	}
	if v, err := Decrypt("plain-legacy"); err != nil || v != "plain-legacy" {
		t.Fatalf("legacy Decrypt = %q, %v", v, err)
	}
}

func TestDecryptRejectsTamperedCiphertext(t *testing.T) {
	t.Setenv("ZEROLSTUN_SECRET_KEY_FILE", filepath.Join(t.TempDir(), "secret.key"))
	enc, err := Encrypt("secret-value")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	tampered := enc[:len(enc)-4] + "AAAA"
	if _, err := Decrypt(tampered); err == nil {
		t.Fatal("expected tampered ciphertext to fail decrypt")
	}
}
