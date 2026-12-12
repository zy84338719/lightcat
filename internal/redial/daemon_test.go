package redial

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPIDRoundTrip(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "x.pid")
	if err := WritePID(p, os.Getpid()); err != nil {
		t.Fatal(err)
	}
	pid, ok := ReadPID(p)
	if !ok || pid != os.Getpid() {
		t.Fatalf("read pid = %d ok=%v", pid, ok)
	}
	if !ProcessAlive(pid) {
		t.Error("self should be alive")
	}
	if _, ok := IsDaemonRunning(p); !ok {
		t.Error("IsDaemonRunning should be true")
	}
	// 死 PID 会被清掉
	if err := WritePID(p, 99999999); err != nil {
		t.Fatal(err)
	}
	if _, ok := IsDaemonRunning(p); ok {
		t.Error("dead pid should not count as running")
	}
	RemovePID(p)
	if _, ok := ReadPID(p); ok {
		t.Error("removed")
	}
}

func TestPIDDirOverride(t *testing.T) {
	if got := PIDDir("/tmp/xyz"); got != "/tmp/xyz" {
		t.Errorf("override = %q", got)
	}
	if got := PIDDir(""); got == "" {
		t.Error("default empty")
	}
}

func TestVersionLess(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"1.7.0", "1.7.1", true},
		{"1.7.0", "1.6.9", false},
		{"v1.7.0", "1.7.0", false},
		{"1.7", "1.7.0", false},
	}
	for _, c := range cases {
		if got := versionLess(c.a, c.b); got != c.want {
			t.Errorf("versionLess(%q,%q)=%v want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestExtractBinaryMissing(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "e.tar.gz")
	if err := os.WriteFile(empty, []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := extractBinary(empty, "lightcat", filepath.Join(dir, "out")); err == nil {
		t.Error("expected error")
	}
}
