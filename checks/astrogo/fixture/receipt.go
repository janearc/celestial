package fixture

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// inputs pins the digests in the original December 5 fetch receipt.
//
//go:embed inputs.sha256
var inputs string

var receiptLine = regexp.MustCompile("(?m)^- `([^`]+)` · .* · [0-9]+ bytes · SHA-256 `([a-f0-9]{64})`")

// Verify checks original input digests and their provenance before use.
func Verify(dir string) error {
	pinned, err := parsePins(inputs)
	if err != nil {
		return err
	}
	names := []string{"de440s.bsp", "naif0012.tls", "finals2000A.all"}
	for _, c := range Cases() {
		names = append(names, c.TableName())
	}
	if len(names) != len(pinned) {
		return fmt.Errorf("comparison needs %d input pins, got %d", len(names), len(pinned))
	}
	for _, name := range names {
		if _, ok := pinned[name]; !ok {
			return fmt.Errorf("missing original SHA-256 for %s", name)
		}
	}
	return verifyInputs(dir, pinned)
}

// parsePins reads the embedded list of original SHA-256 digests.
func parsePins(text string) (map[string][sha256.Size]byte, error) {
	pinned := make(map[string][sha256.Size]byte)
	for line := range strings.Lines(strings.TrimSpace(text)) {
		fields := strings.Fields(line)
		if len(fields) != 2 || filepath.Base(fields[1]) != fields[1] {
			return nil, fmt.Errorf("invalid comparison pin %q", strings.TrimSpace(line))
		}
		raw, err := hex.DecodeString(fields[0])
		if err != nil || len(raw) != sha256.Size {
			return nil, fmt.Errorf("invalid pinned SHA-256 for %s", fields[1])
		}
		if _, ok := pinned[fields[1]]; ok {
			return nil, fmt.Errorf("duplicate comparison pin for %s", fields[1])
		}
		pinned[fields[1]] = [sha256.Size]byte(raw)
	}
	return pinned, nil
}

// verifyInputs requires matching original digests in the receipt and on disk.
func verifyInputs(dir string, pinned map[string][sha256.Size]byte) error {
	text, err := os.ReadFile(filepath.Join(dir, "FETCHED.md"))
	if err != nil {
		return err
	}
	recorded := make(map[string]string)
	for _, match := range receiptLine.FindAllStringSubmatch(string(text), -1) {
		if old, exists := recorded[match[1]]; exists && old != match[2] {
			return fmt.Errorf("conflicting receipts for %s", match[1])
		}
		recorded[match[1]] = match[2]
	}
	for name, want := range pinned {
		if recorded[name] != hex.EncodeToString(want[:]) {
			return fmt.Errorf("receipt for %s does not match its original SHA-256 pin", name)
		}
		if err := verifyFile(filepath.Join(dir, name), want); err != nil {
			return err
		}
	}
	return nil
}

// verifyFile checks an input against its pinned digest.
func verifyFile(path string, want [sha256.Size]byte) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if got := [sha256.Size]byte(h.Sum(nil)); got != want {
		return fmt.Errorf("%s: SHA-256 %x, expected original %x", path, got, want)
	}
	return nil
}
