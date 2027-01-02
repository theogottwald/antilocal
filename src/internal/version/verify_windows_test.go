//go:build windows

package version

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyBinarySignatureRejectsUnsignedBinary(t *testing.T) {
	p := filepath.Join(t.TempDir(), "unsigned.exe")
	if err := os.WriteFile(p, []byte("MZ\x90\x00not a signed executable"), 0o700); err != nil {
		t.Fatal(err)
	}
	err := VerifyBinarySignature(p)
	if err == nil {
		t.Fatal("expected unsigned binary to be rejected, got nil")
	}
	if !strings.Contains(err.Error(), "TRUST_E_NOSIGNATURE") && !strings.Contains(err.Error(), "rejected") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestVerifyBinarySignatureRejectsWrongPublisher(t *testing.T) {
	// C:\Windows\System32\notepad.exe is validly Authenticode-signed by Microsoft,
	// so it must fail publisher CN pinning (not signed by Theo Robert Gottwald).
	notepad := filepath.Join(os.Getenv("SystemRoot"), "System32", "notepad.exe")
	if _, err := os.Stat(notepad); err != nil {
		t.Skip("notepad.exe not present")
	}
	err := VerifyBinarySignature(notepad)
	if err == nil {
		t.Fatal("expected Microsoft-signed notepad.exe to fail publisher pinning, got nil")
	}
	// Either WinVerifyTrust catalog-only error or explicit untrusted publisher rejection.
	if !strings.Contains(err.Error(), "untrusted publisher") && !strings.Contains(err.Error(), "rejected") && !strings.Contains(err.Error(), "CryptQueryObject") {
		t.Fatalf("unexpected error for foreign-signed binary: %v", err)
	}
}

func TestVerifyBinarySignatureAcceptsSignedAndRejectsTamperedAntiLocal(t *testing.T) {
	// Locate the signed dist\antilocal.exe relative to src\internal\version.
	signedExe := filepath.Join("..", "..", "..", "dist", "antilocal.exe")
	raw, err := os.ReadFile(signedExe)
	if err != nil {
		t.Skipf("signed dist\\antilocal.exe not available for integration check: %v", err)
	}

	if err := VerifyBinarySignature(signedExe); err != nil {
		t.Fatalf("expected signed dist\\antilocal.exe to pass Authenticode + publisher verification, got: %v", err)
	}

	// Flip 1 byte in the middle of the binary — must be rejected as tampered!
	tampered := make([]byte, len(raw))
	copy(tampered, raw)
	tampered[len(tampered)/2] ^= 0xFF
	tamperedPath := filepath.Join(t.TempDir(), "tampered.exe")
	if err := os.WriteFile(tamperedPath, tampered, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := VerifyBinarySignature(tamperedPath); err == nil {
		t.Fatal("expected 1-byte tampered executable to be rejected, got nil")
	}

	// Temporarily change ExpectedSignerCN — must reject valid Certum cert with wrong publisher!
	origCN := ExpectedSignerCN
	ExpectedSignerCN = "Some Other Publisher"
	defer func() { ExpectedSignerCN = origCN }()
	err = VerifyBinarySignature(signedExe)
	if err == nil || !strings.Contains(err.Error(), "untrusted publisher") {
		t.Fatalf("expected untrusted publisher error when ExpectedSignerCN mismatches, got: %v", err)
	}
}
