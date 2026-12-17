package engine

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"strings"

	"flashget-go/internal/types"
)

func VerifyFileChecksum(path, algo, expected string) (types.ChecksumResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return types.ChecksumResult{}, fmt.Errorf("open file: %w", err)
	}
	defer f.Close()

	var h hash.Hash
	switch strings.ToLower(strings.TrimSpace(algo)) {
	case "md5":
		h = md5.New()
	case "sha256", "sha-256", "":
		h = sha256.New()
	default:
		return types.ChecksumResult{}, fmt.Errorf("unsupported algorithm %q", algo)
	}

	if _, err := io.CopyBuffer(h, f, make([]byte, 256*1024)); err != nil {
		return types.ChecksumResult{}, fmt.Errorf("hash file: %w", err)
	}
	actual := hex.EncodeToString(h.Sum(nil))
	exp := strings.TrimSpace(strings.ToLower(expected))
	var match *bool
	if exp != "" {
		b := actual == exp
		match = &b
	}
	return types.ChecksumResult{Actual: actual, Match: match}, nil
}
