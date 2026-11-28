package baseline

import (
	"math"
	"sort"
	"strings"
	"testing"
)

func TestRates_FixedTable(t *testing.T) {
	r, err := loadRates()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for c, v := range r {
		got = append(got, c)
		if v <= 0 || math.IsInf(v, 0) || math.IsNaN(v) {
			t.Errorf("%s = %v", c, v)
		}
	}
	sort.Strings(got)
	want := "AUD BRL CAD CHF DKK EUR IDR KZT MXN NOK PLN RUB TRY UAH USD"
	if strings.Join(got, " ") != want {
		t.Fatalf("currencies = %v, want %s", got, want)
	}
	if r["EUR"] != 1 {
		t.Errorf("EUR = %v", r["EUR"])
	}
}

func TestRates_Rate(t *testing.T) {
	r, err := loadRates()
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := r.rate("EUR"); !ok || v != 1 {
		t.Errorf("EUR = %v, %v", v, ok)
	}
	if v, ok := r.rate("PLN"); !ok || v != 0.2231128125373848546476851298002153 {
		t.Errorf("PLN = %v, %v", v, ok)
	}
	if _, ok := r.rate("XAU"); ok {
		t.Error("XAU should be missing")
	}
}
