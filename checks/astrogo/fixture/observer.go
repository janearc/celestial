package fixture

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

// Observation is an airless Horizons apparent place and the inputs to the
// local rotation. LAST is expressed in hours. Range is in astronomical units.
type Observation struct{ JD, RA, Dec, Az, Alt, LAST, Range float64 }

// ReadObserver reads one five-row, airless Horizons observer table.
func ReadObserver(path string) ([]Observation, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	header, table, ok := strings.Cut(string(data), "$$SOE")
	if !ok || !strings.Contains(header, "NO (AIRLESS)") || !strings.Contains(header, "Date_________JDUT") || !strings.Contains(header, "L_Ap_Sid_Time") {
		return nil, fmt.Errorf("%s: missing airless JDUT observer table", path)
	}
	table, _, ok = strings.Cut(table, "$$EOE")
	if !ok {
		return nil, fmt.Errorf("%s: no end-of-table marker", path)
	}
	rows := csv.NewReader(strings.NewReader(strings.TrimSpace(table)))
	rows.TrimLeadingSpace = true
	var observations []Observation
	for {
		row, err := rows.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(row) != 11 {
			return nil, fmt.Errorf("%s: got %d columns, want 11", path, len(row))
		}
		var v [7]float64
		for i, col := range [...]int{0, 3, 4, 5, 6, 7, 8} {
			v[i], err = strconv.ParseFloat(strings.TrimSpace(row[col]), 64)
			if err != nil || math.IsInf(v[i], 0) || math.IsNaN(v[i]) {
				return nil, fmt.Errorf("%s: invalid column %d: %q", path, col, row[col])
			}
		}
		observations = append(observations, Observation{v[0], v[1], v[2], v[3], v[4], v[5], v[6]})
	}
	if len(observations) != RowsPerTable {
		return nil, fmt.Errorf("%s: got %d rows, want %d", path, len(observations), RowsPerTable)
	}
	return observations, nil
}
