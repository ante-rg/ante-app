package http

import (
	"testing"

	"github.com/ante-rg/ante-app/api/internal/gen"
)

func TestDayFor(t *testing.T) {
	m := activeModel{MinDay: 7, MaxDay: 28, Card: card{DefaultDay: new(int32(14))}}
	const msg = "as_of_day must be a Monday: divisible by 7, from 7 to 28"
	for _, c := range []struct {
		name string
		in   *int
		want int32
		err  string
	}{
		{"nil uses card default", nil, 14, ""},
		{"first", new(7), 7, ""},
		{"middle", new(21), 21, ""},
		{"last", new(28), 28, ""},
		{"zero", new(0), 0, msg},
		{"not a Monday", new(8), 0, msg},
		{"above max", new(35), 0, msg},
		{"negative", new(-7), 0, msg},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := m.dayFor(c.in)
			var text string
			if err != nil {
				text = err.Error()
			}
			if got != c.want || text != c.err {
				t.Fatalf("got %d, %q; want %d, %q", got, text, c.want, c.err)
			}
		})
	}
	for name, c := range map[string]struct {
		def  *int32
		want int32
	}{
		"no default": {nil, 28}, "too large": {new(int32(999)), 28},
		"too small": {new(int32(0)), 7},
	} {
		if got := (activeModel{MinDay: 7, MaxDay: 28, Card: card{DefaultDay: c.def}}).defaultDay(); got != c.want {
			t.Errorf("%s: defaultDay = %d, want %d", name, got, c.want)
		}
	}
}

func TestDayFor_CardNeedsDayZero(t *testing.T) {
	for _, raw := range []string{`{}`, `{"day_zero":20240101}`, `{"day_zero":"01.01.2024"}`} {
		if _, err := parseCard([]byte(raw)); err == nil {
			t.Errorf("parseCard(%s): no error", raw)
		}
	}
}

func TestBand_NullScore(t *testing.T) {
	high, elevated := new(0.8), new(0.5)
	if b := band(nil, high, elevated); b != nil {
		t.Fatalf("band = %v, want nil", *b)
	}
	for score, want := range map[float64]gen.Band{0.9: gen.High, 0.6: gen.Elevated, 0.1: gen.Low} {
		if b := band(&score, high, elevated); b == nil || *b != want {
			t.Errorf("band(%v) = %v, want %s", score, b, want)
		}
	}
	if b := band(new(0.0), nil, nil); b == nil || *b != gen.Low {
		t.Errorf("band(0) without cut-offs = %v, want low", b)
	}
}
