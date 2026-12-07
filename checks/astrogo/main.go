// Command compare runs the two pointing paths without network access.
package main

import (
	"context"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/TuSKan/astrogo/angle"
	"github.com/TuSKan/astrogo/atmosphere"
	"github.com/TuSKan/astrogo/coord"
	eph "github.com/TuSKan/astrogo/ephemeris"
	"github.com/TuSKan/astrogo/ephemeris/jpl"
	"github.com/TuSKan/astrogo/epoch"
	"github.com/TuSKan/astrogo/remote"
	"github.com/TuSKan/astrogo/unit"
	"github.com/janearc/celestial/checks/astrogo/fixture"
	"github.com/janearc/celestial/measure"
	"github.com/janearc/celestial/sky"
)

// Angle/time conversions are unit definitions.
const (
	arcsecPerDeg  = 3600
	degPerHour    = 15
	secondsPerDay = 86400
)

type horizontal struct{ az, alt float64 }
type skyStats struct {
	maxCel, maxAstro, maxBetween, maxLAST float64
	between                               []float64
	worst                                 string
}

// main reports comparison failures and exits nonzero.
func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

// run sets up the offline provider and writes both comparisons.
func run() error {
	dir, err := fixture.DataDir()
	if err != nil {
		return err
	}
	if err := fixture.Verify(dir); err != nil {
		return err
	}
	remote.SetOffline(true)
	cache, err := os.MkdirTemp("", "celestial-astrogo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cache)
	cacheURL := url.URL{Scheme: "file", Path: cache}
	remote.SetDataDir(cacheURL.String())
	for src, dst := range map[string]string{"de440s.bsp": "jpl/planets/de440s.bsp", "naif0012.tls": "jpl/lsk/naif0012.tls"} {
		if err := copyFile(filepath.Join(dir, src), filepath.Join(cache, dst)); err != nil {
			return err
		}
	}
	eop, err := os.Open(filepath.Join(dir, "finals2000A.all"))
	if err != nil {
		return err
	}
	table, err := epoch.ParseFinals2000A(eop)
	closeErr := eop.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	epoch.RegisterModel(table)
	provider, err := jpl.NewProvider(context.Background(), eph.Planets, "de440s")
	if err != nil {
		return err
	}
	defer provider.Close()
	if err := writePointing(dir, provider); err != nil {
		return err
	}
	return writeClocks(dir, table)
}

// copyFile seeds the scratch kernel cache from a recorded input.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return err
}

// writePointing compares both local directions against the Horizons direction.
func writePointing(dir string, provider eph.Provider) error {
	return writeCSV(filepath.Join(dir, "rc-pointing.csv"), []string{"window", "site", "target", "jd_utc", "horizons_az_deg", "horizons_alt_deg", "celestial_az_deg", "celestial_alt_deg", "astrogo_az_deg", "astrogo_alt_deg", "celestial_horizons_sep_arcsec", "astrogo_horizons_sep_arcsec", "celestial_astrogo_sep_arcsec", "astrogo_last_minus_horizons_arcsec", "horizons_range_au", "astrogo_range_au", "astrogo_minus_horizons_range_au"}, func(w *csv.Writer) error {
		ids := map[string]eph.ID{"sun": eph.Sun, "moon": eph.Moon, "venus": eph.Venus}
		var stats skyStats
		for _, c := range fixture.Cases() {
			site, target := c.Site, c.Target
			celSite, err := sky.OnEarth(measure.Degrees(site.Lat), measure.Degrees(site.Lon), measure.Metres(site.HeightKM*1000))
			if err != nil {
				return err
			}
			astroSite, err := coord.NewGeodetic(angle.LatDeg(site.Lat), angle.LonDeg(site.Lon), unit.Meters(site.HeightKM*1000))
			if err != nil {
				return err
			}
			obs, err := fixture.ReadObserver(filepath.Join(dir, c.TableName()))
			if err != nil {
				return err
			}
			start, err := time.Parse("2006-01-02 15:04", c.Window.Start)
			if err != nil {
				return err
			}
			for index, row := range obs {
				wantJD := epoch.FromGo(start.Add(time.Duration(index) * 6 * time.Hour)).JD()
				if row.JD != wantJD {
					return fmt.Errorf("%s: row %d has JD %.9f, want %.9f", c.TableName(), index, row.JD, wantJD)
				}
				ref := horizontal{row.Az, row.Alt}
				cel, err := localDirection(celSite, site.Lon, row)
				if err != nil {
					return err
				}
				astro, last, distance, err := astroDirection(provider, astroSite, site.Lon, ids[target.Name], row.JD)
				if err != nil {
					return fmt.Errorf("%s %s JD %.6f: %w", site.Name, target.Name, row.JD, err)
				}
				celDiff, astroDiff, crossDiff := separation(cel, ref), separation(astro, ref), separation(cel, astro)
				lastDiff := math.Remainder(last-degPerHour*row.LAST, 360) * arcsecPerDeg
				stats.maxCel = max(stats.maxCel, celDiff)
				stats.maxAstro = max(stats.maxAstro, astroDiff)
				if len(stats.between) == 0 || crossDiff > stats.maxBetween {
					stats.maxBetween = crossDiff
					stats.worst = fmt.Sprintf("%s, %s, JD UTC %.2f", site.Name, target.Name, row.JD)
				}
				stats.between = append(stats.between, crossDiff)
				stats.maxLAST = max(stats.maxLAST, math.Abs(lastDiff))
				cells := append([]string{c.Window.Name, site.Name, target.Name}, numbers(row.JD, ref.az, ref.alt, cel.az, cel.alt, astro.az, astro.alt, celDiff, astroDiff, crossDiff, lastDiff, row.Range, distance)...)
				cells = append(cells, strconv.FormatFloat(distance-row.Range, 'g', 12, 64))
				if err := w.Write(cells); err != nil {
					return err
				}
			}
		}
		slices.Sort(stats.between)
		n := len(stats.between)
		median := (stats.between[(n-1)/2] + stats.between[n/2]) / 2
		fmt.Printf("Celestial–AstroGo pointing deviation (%d cases):\n", n)
		fmt.Printf("  median %.6f arcseconds; maximum %.6f arcseconds (%s)\n", median, stats.maxBetween, stats.worst)
		fmt.Printf("  versus Horizons, maximum %.6f arcseconds (Celestial), %.6f arcseconds (AstroGo)\n", stats.maxCel, stats.maxAstro)
		fmt.Printf("  AstroGo–Horizons sidereal time, maximum %.6f arcseconds\n", stats.maxLAST)
		return nil
	})
}

// localDirection rotates the Horizons apparent direction through Celestial.
func localDirection(site *sky.Place, lon float64, row fixture.Observation) (horizontal, error) {
	eq, err := sky.NewEquatorial(measure.Degrees(row.RA), measure.Degrees(row.Dec))
	if err != nil {
		return horizontal{}, err
	}
	point := site.Local(*eq, measure.Degrees(degPerHour*row.LAST-lon))
	return horizontal{point.Azimuth().InDegrees(), point.Altitude().InDegrees()}, nil
}

// astroDirection runs AstroGo from its local kernel through the horizon.
func astroDirection(provider eph.Provider, site *coord.Geodetic, lon float64, target eph.ID, jd float64) (horizontal, float64, float64, error) {
	at := epoch.FromJD(jd, epoch.UTC)
	ctx, err := coord.NewContext(at, site, atmosphere.Refraction{})
	if err != nil {
		return horizontal{}, 0, 0, err
	}
	state, err := eph.At(provider, at).Apparent(target, eph.Site(ctx))
	if err != nil {
		return horizontal{}, 0, 0, err
	}
	pos := ctx.TopocentricToObserved(state.Pos)
	gast, err := at.GAST()
	return horizontal{pos.Az().Degrees(), pos.Alt().Degrees()}, gast.Degrees() + lon, state.Pos.Norm(), err
}

// separation compares directions on the sphere, including near a wrap or pole.
func separation(a, b horizontal) float64 {
	radians := math.Pi / 180
	dAlt := (a.alt - b.alt) * radians / 2
	dAz := math.Remainder(a.az-b.az, 360) * radians / 2
	h := math.Pow(math.Sin(dAlt), 2) + math.Cos(a.alt*radians)*math.Cos(b.alt*radians)*math.Pow(math.Sin(dAz), 2)
	return 2 * math.Asin(math.Sqrt(min(1, max(0, h)))) / radians * arcsecPerDeg
}

// writeClocks compares the two clock conversions at the recorded instants.
func writeClocks(dir string, table *epoch.Table) error {
	dates := []time.Time{
		time.Date(2000, 1, 1, 12, 0, 0, 0, time.UTC),
		time.Date(2016, 12, 31, 23, 59, 59, 0, time.UTC),
		time.Date(2017, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2024, 11, 1, 12, 0, 0, 0, time.UTC),
		time.Date(2024, 11, 2, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 21, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC),
	}
	return writeCSV(filepath.Join(dir, "rc-clocks.csv"), []string{"utc", "scale", "celestial_jd1", "celestial_jd2", "astrogo_jd1", "astrogo_jd2", "celestial_minus_astrogo_us"}, func(w *csv.Writer) error {
		maxDelta := map[string]float64{}
		for _, date := range dates {
			cel, err := sky.Calendar(date.Year(), int(date.Month()), date.Day(), date.Hour(), date.Minute(), float64(date.Second()), sky.UTC())
			if err != nil {
				return err
			}
			astro := epoch.FromGo(date)
			eop, err := table.EOP(astro.MJD())
			if err != nil {
				return err
			}
			for _, scale := range []struct {
				name  string
				cel   sky.Scale
				astro epoch.Time
			}{{"TAI", sky.TAI(), astro.TAI()}, {"TT", sky.TT(), astro.TT()}, {"TDB", sky.TDB(), astro.TDB()}, {"UT1", sky.UT1(), astro.UT1Using(eop.DUT1)}} {
				var instant *sky.Instant
				if scale.cel == sky.UT1() {
					instant, err = cel.UT1(measure.Seconds(eop.DUT1))
				} else {
					instant, err = cel.On(scale.cel)
				}
				if err != nil {
					return fmt.Errorf("%s %s: %w", date, scale.name, err)
				}
				c1, c2 := instant.Julian()
				a1, a2 := scale.astro.JDParts()
				delta := ((c1 - a1) + (c2 - a2)) * secondsPerDay * 1e6
				maxDelta[scale.name] = max(maxDelta[scale.name], math.Abs(delta))
				fields := roundTripNumbers(c1, c2, a1, a2, delta)
				if err := w.Write(append([]string{date.Format(time.RFC3339), scale.name}, fields...)); err != nil {
					return err
				}
			}
		}
		fmt.Printf("Celestial–AstroGo clock deviation (%d instants; maximum absolute difference in microseconds):\n", len(dates))
		for _, name := range []string{"TAI", "TT", "UT1", "TDB"} {
			fmt.Printf("  %s %.6f\n", name, maxDelta[name])
		}
		return nil
	})
}

// writeCSV replaces an output only after all CSV rows were written.
func writeCSV(path string, header []string, rows func(*csv.Writer) error) error {
	out, err := os.CreateTemp(filepath.Dir(path), ".astrogo-*.csv")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	defer out.Close()
	w := csv.NewWriter(out)
	if err := w.Write(header); err != nil {
		return err
	}
	if err := rows(w); err != nil {
		return err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), path)
}

// numbers formats the pointing columns at fixed precision.
func numbers(values ...float64) []string {
	result := make([]string, len(values))
	for i, value := range values {
		result[i] = strconv.FormatFloat(value, 'f', 12, 64)
	}
	return result
}

// The clock operands must remain exact enough to reproduce the small delta.
func roundTripNumbers(values ...float64) []string {
	fields := make([]string, len(values))
	for i, value := range values {
		fields[i] = strconv.FormatFloat(value, 'g', -1, 64)
	}
	return fields
}
