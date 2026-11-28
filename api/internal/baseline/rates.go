package baseline

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const ratesFile = "fx_eur_nbk_2026-11-26_v1.csv"

//go:embed fx_eur_nbk_2026-11-26_v1.csv
var ratesCSV string

type rates map[string]float64

func loadRates() (rates, error) {
	r := rates{}
	for i, line := range strings.Split(ratesCSV, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") || line == "currency,eur_per_unit" {
			continue
		}
		f := strings.Split(line, ",")
		if len(f) != 2 {
			return nil, fmt.Errorf("%s line %d: want 2 fields, got %d", ratesFile, i+1, len(f))
		}
		v, err := strconv.ParseFloat(f[1], 64)
		if err != nil || v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			return nil, fmt.Errorf("%s line %d: bad rate %q", ratesFile, i+1, f[1])
		}
		if _, dup := r[f[0]]; dup {
			return nil, fmt.Errorf("%s line %d: duplicate %s", ratesFile, i+1, f[0])
		}
		r[f[0]] = v
	}
	if r["EUR"] != 1 {
		return nil, fmt.Errorf("%s: EUR must be present and 1", ratesFile)
	}
	return r, nil
}

func (r rates) rate(currency string) (float64, bool) {
	v, ok := r[currency]
	return v, ok
}
