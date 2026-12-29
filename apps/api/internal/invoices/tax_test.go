package invoices

import (
	"testing"
	"time"
)

func TestSplit(t *testing.T) {
	for name, tc := range map[string]struct {
		total, rate int
		same        bool
		want        Amounts
	}{
		"18% within the state":      {49900, 1800, true, Amounts{49900, 42288, 3806, 3806, 0}},
		"18% across states":         {49900, 1800, false, Amounts{49900, 42288, 0, 0, 7612}},
		"odd tax stays in price":    {10000, 1800, true, Amounts{10000, 8476, 762, 762, 0}},
		"no tax":                    {49900, 0, true, Amounts{49900, 49900, 0, 0, 0}},
		"nothing paid":              {0, 1800, true, Amounts{}},
		"fractional rate, 0.25%":    {100000, 25, false, Amounts{100000, 99751, 0, 0, 249}},
		"one unit cannot carry tax": {1, 1800, true, Amounts{1, 1, 0, 0, 0}},
	} {
		got := Split(tc.total, tc.rate, tc.same)
		if got != tc.want {
			t.Errorf("%s: got %+v, want %+v", name, got, tc.want)
		}
		if got.Taxable+got.CGST+got.SGST+got.IGST != got.Total {
			t.Errorf("%s: the parts do not add up to the total: %+v", name, got)
		}
		if got.CGST != got.SGST {
			t.Errorf("%s: central and state GST differ: %+v", name, got)
		}
	}
}

func TestFinancialYearFollowsIndianTime(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-29T10:00:00Z": "2627",
		"2027-03-31T18:29:59Z": "2627", // 23:59 on 31 March in India
		"2027-03-31T18:30:00Z": "2728", // midnight, 1 April in India
		"2027-04-01T00:00:00Z": "2728",
		"2100-01-01T00:00:00Z": "9900",
	} {
		when, _ := time.Parse(time.RFC3339, at)
		if got := FinancialYear(when); got != want {
			t.Errorf("%s: got %s, want %s", at, got, want)
		}
	}
}

func TestNumberFitsGSTLimit(t *testing.T) {
	if n := Number("RC", "2627", 1); n != "RC/2627/00001" {
		t.Errorf("got %s", n)
	}
	if n := Number("ABCDE", "2627", 99999); len(n) > 16 {
		t.Errorf("%s is longer than 16 characters", n)
	}
}

func TestGSTINAndState(t *testing.T) {
	for _, ok := range []string{"29ABCDE1234F1Z5", "07AAACR5055K1Z9"} {
		if !ValidGSTIN(ok) {
			t.Errorf("%s refused", ok)
		}
	}
	for _, bad := range []string{"", "29abcde1234f1z5", "00ABCDE1234F1Z5", "29ABCDE1234F1X5", "29ABCDE1234F1Z", "99ABCDE1234F1Z5"} {
		if ValidGSTIN(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	for code, want := range map[string]bool{"29": true, "01": true, "38": true, "97": true, "00": false, "39": false, "9": false, "KA": false, "": false} {
		if ValidState(code) != want {
			t.Errorf("state %q: got %v", code, !want)
		}
	}
}
