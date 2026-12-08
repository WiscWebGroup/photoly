package ai

import (
	"bytes"
	"testing"
)

// Stored originals over the 20 MiB upload cap must still be readable for AI jobs.
func TestReadLimitStoredVsUpload(t *testing.T) {
	big := bytes.Repeat([]byte{1}, maxImageBytes+1)
	if _, err := readBounded(bytes.NewReader(big)); err == nil {
		t.Fatal("upload over maxImageBytes accepted")
	}
	if data, err := readLimit(bytes.NewReader(big), maxStoredImageBytes); err != nil || len(data) != len(big) {
		t.Fatalf("stored read failed: %v", err)
	}
	if _, err := readLimit(bytes.NewReader(big), 10); err == nil {
		t.Fatal("over-limit stored read accepted")
	}
}
