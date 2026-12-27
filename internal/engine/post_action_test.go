package engine

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractArchiveSafe_ZipAndZipSlip(t *testing.T) {
	dir := t.TempDir()

	// 1. Valid zip
	goodZip := filepath.Join(dir, "good.zip")
	f, err := os.Create(goodZip)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, err := zw.Create("sub/hello.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("hello argon"))
	_ = zw.Close()
	_ = f.Close()

	dest := filepath.Join(dir, "out-good")
	if _, err := ExtractArchiveSafe(goodZip, dest); err != nil {
		t.Fatalf("ExtractArchiveSafe good.zip failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "sub", "hello.txt"))
	if err != nil || string(got) != "hello argon" {
		t.Fatalf("unexpected extracted content: %q err=%v", string(got), err)
	}

	// 2. Zip-slip traversal must be rejected
	evilZip := filepath.Join(dir, "evil.zip")
	ef, err := os.Create(evilZip)
	if err != nil {
		t.Fatal(err)
	}
	ezw := zip.NewWriter(ef)
	ew, err := ezw.Create("../../escaped.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = ew.Write([]byte("pwn"))
	_ = ezw.Close()
	_ = ef.Close()

	evilDest := filepath.Join(dir, "out-evil")
	if _, err := ExtractArchiveSafe(evilZip, evilDest); err == nil {
		t.Fatalf("expected zip-slip archive to be rejected")
	}
	if _, err := os.Stat(filepath.Join(dir, "escaped.txt")); err == nil {
		t.Fatalf("zip-slip wrote outside destination directory")
	}
}

func TestExtractArchiveSafe_TarGzAndSymlink(t *testing.T) {
	dir := t.TempDir()

	// 1. Valid tar.gz
	goodTgz := filepath.Join(dir, "good.tar.gz")
	f, err := os.Create(goodTgz)
	if err != nil {
		t.Fatal(err)
	}
	gw := gzip.NewWriter(f)
	tw := tar.NewWriter(gw)
	body := []byte("tar payload")
	_ = tw.WriteHeader(&tar.Header{Name: "data/file.txt", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gw.Close()
	_ = f.Close()

	dest := filepath.Join(dir, "out-tgz")
	if _, err := ExtractArchiveSafe(goodTgz, dest); err != nil {
		t.Fatalf("ExtractArchiveSafe good.tar.gz failed: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dest, "data", "file.txt"))
	if err != nil || string(got) != "tar payload" {
		t.Fatalf("unexpected tar.gz content: %q err=%v", string(got), err)
	}

	// 2. Symlink inside tar.gz must be rejected
	symTgz := filepath.Join(dir, "sym.tar.gz")
	sf, err := os.Create(symTgz)
	if err != nil {
		t.Fatal(err)
	}
	sgw := gzip.NewWriter(sf)
	stw := tar.NewWriter(sgw)
	_ = stw.WriteHeader(&tar.Header{Name: "link", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink})
	_ = stw.Close()
	_ = sgw.Close()
	_ = sf.Close()

	if _, err := ExtractArchiveSafe(symTgz, filepath.Join(dir, "out-sym")); err == nil {
		t.Fatalf("expected symlink in tar.gz to be rejected")
	}
}
