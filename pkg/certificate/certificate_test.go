package certificate

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEnsureLocalCACreatesReusesAndRenews(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	opts := LocalCAOptions{
		Directory:   dir,
		Name:        "test local CA",
		Validity:    48 * time.Hour,
		RenewBefore: 12 * time.Hour,
		Now:         now,
	}

	first, err := EnsureLocalCA(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !first.Renewed {
		t.Fatal("new certificate must be marked renewed")
	}
	keyInfo, err := os.Stat(filepath.Join(dir, "local-ca-key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm() != 0600 {
		t.Fatalf("private key permissions = %o, want 600", keyInfo.Mode().Perm())
	}

	second, err := EnsureLocalCA(opts)
	if err != nil {
		t.Fatal(err)
	}
	if second.Renewed {
		t.Fatal("valid certificate should be reused")
	}
	if second.Fingerprint != first.Fingerprint {
		t.Fatal("reused certificate fingerprint changed")
	}

	opts.Now = now.Add(40 * time.Hour)
	third, err := EnsureLocalCA(opts)
	if err != nil {
		t.Fatal(err)
	}
	if !third.Renewed {
		t.Fatal("certificate near expiry should be renewed")
	}
	if third.Fingerprint == first.Fingerprint {
		t.Fatal("renewed certificate fingerprint did not change")
	}
}

func TestLoadCARejectsMismatchedPrivateKey(t *testing.T) {
	now := time.Date(2026, 7, 26, 12, 0, 0, 0, time.UTC)
	certA, _, _, err := generateLocalCA("test", 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	_, keyB, _, err := generateLocalCA("test", 24*time.Hour, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCA("test", certA, keyB); err == nil {
		t.Fatal("mismatched private key was accepted")
	}
}
