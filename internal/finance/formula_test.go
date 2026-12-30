package finance

import (
	"strings"
	"testing"

	"github.com/shopspring/decimal"
)

func TestFormulas(t *testing.T) {
	values := map[string]string{"A": "1500", "NET_INT": "4200", "FEES": "700", "ZERO": "0", "BIG": "999999999999999"}
	of := func(code string) *decimal.Decimal {
		if text, ok := values[code]; ok {
			d := decimal.RequireFromString(text)
			return &d
		}
		return nil // a blank
	}
	for text, want := range map[string]string{
		"A": "1500", " a + 2 ": "1502", "A - 100 - 200": "1200", "A / 10 / 3": "50", "2 + 3 * 4": "14", "(2 + 3) × 4": "20",
		"−A ÷ (NET_INT + FEES) × 100": "-30.6122448980", "-A + A": "0", "--A": "1500", "2 * -3": "-6", "1.5*2": "3", "0 / A": "0",
		"A / ZERO": "", "A / (FEES - 700)": "", "MISSING + 1": "", "0 * MISSING": "", "(1 / ZERO) * 0": "",
		"BIG * BIG": "999999999999998000000000000001", "BIG * BIG * BIG": "", "A / 3 * 3": "1500",
	} {
		f, err := readFormula(text)
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		got := ""
		if v := f.value(of); v != nil {
			got = v.String()
			if !strings.Contains(want, ".") {
				got = v.Round(10).String()
			} else if v.Round(10).Equal(decimal.RequireFromString(want)) {
				got = want
			}
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", text, got, want)
		}
	}
	f, _ := readFormula("A + B * (A - C)")
	if got := strings.Join(f.codes(nil), " "); got != "A B C" {
		t.Errorf("got codes %s", got)
	}
}

func TestWrongFormulas(t *testing.T) {
	for _, text := range []string{
		"", " ", "A +", "+", "A B", "(A", "A)", "()", "SUM(A)", "A ** 2", "A ^ 2", "A % 2", "A; B", "A = B", "'A'", "A.B", "1,000", "1e9",
		"__import__('os')", "A || B", "$1", "é", "2 3", "A(2)", "1234567890123456", strings.Repeat("(", 2000), strings.Repeat("A+", 500) + "A",
	} {
		if _, err := readFormula(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}
