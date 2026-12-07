package fixture

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadObserver(t *testing.T) {
	text := "Atmos refraction: NO (AIRLESS)\nDate_________JDUT,L_Ap_Sid_Time\n$$SOE\n" +
		strings.Repeat("2460615.5, ,m, 216.6, -14.5, 164.5, -74.9, 2.718, 0.9926, -0.4799,\n", RowsPerTable) + "$$EOE\n"
	path := filepath.Join(t.TempDir(), "observer.txt")
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
	rows, err := ReadObserver(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := rows[0], (Observation{2460615.5, 216.6, -14.5, 164.5, -74.9, 2.718, 0.9926}); got != want {
		t.Fatalf("first observation is %+v, want %+v", got, want)
	}
	if err := os.WriteFile(path, []byte(strings.ReplaceAll(text, "NO (AIRLESS)", "YES")), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadObserver(path); err == nil {
		t.Fatal("accepted a refracted table")
	}
}
