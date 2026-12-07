package fixture

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyInputs(t *testing.T) {
	const name = "north-sun.txt"
	original := []byte("table from north site")
	substitute := []byte("table from south site")
	pins := map[string][sha256.Size]byte{name: sha256.Sum256(original)}
	for _, test := range []struct {
		name    string
		file    []byte
		receipt []byte
		wantErr string
	}{
		{"original", original, original, ""},
		{"changed file", substitute, original, "expected original"},
		{"matching receipt for mislabeled table", substitute, substitute, "does not match its original SHA-256 pin"},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, name), test.file, 0644); err != nil {
				t.Fatal(err)
			}
			receipt := fmt.Sprintf("- `%s` · recorded · %d bytes · SHA-256 `%x` · fixture.\n", name, len(test.receipt), sha256.Sum256(test.receipt))
			if err := os.WriteFile(filepath.Join(dir, "FETCHED.md"), []byte(receipt), 0644); err != nil {
				t.Fatal(err)
			}
			err := verifyInputs(dir, pins)
			if test.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if test.wantErr != "" && (err == nil || !strings.Contains(err.Error(), test.wantErr)) {
				t.Fatalf("verifyInputs: got %v, want error containing %q", err, test.wantErr)
			}
		})
	}
}
