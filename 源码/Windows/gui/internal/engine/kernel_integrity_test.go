package engine

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"zerolstun_gui/internal/config"
)

func TestVerifyKernelIntegrity(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "zerolstun.exe")
	data := []byte("fake-kernel-binary")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	old := config.ExpectedKernelSHA256
	defer func() { config.ExpectedKernelSHA256 = old }()

	config.ExpectedKernelSHA256 = ""
	if err := verifyKernelIntegrity(path); err != nil {
		t.Fatalf("empty expectation should skip check: %v", err)
	}

	sum := sha256.Sum256(data)
	config.ExpectedKernelSHA256 = strings.ToUpper(hex.EncodeToString(sum[:]))
	if err := verifyKernelIntegrity(path); err != nil {
		t.Fatalf("matching hash should pass: %v", err)
	}

	config.ExpectedKernelSHA256 = strings.Repeat("0", 64)
	if err := verifyKernelIntegrity(path); err == nil || !strings.Contains(err.Error(), "完整性校验失败") {
		t.Fatalf("mismatched hash should fail, got %v", err)
	}

	if err := os.WriteFile(path, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	config.ExpectedKernelSHA256 = strings.ToUpper(hex.EncodeToString(sum[:]))
	if err := verifyKernelIntegrity(path); err == nil || !strings.Contains(err.Error(), "完整性校验失败") {
		t.Fatalf("tampered file should fail, got %v", err)
	}
}
