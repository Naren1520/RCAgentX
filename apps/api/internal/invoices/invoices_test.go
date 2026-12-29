package invoices

import (
	"strings"
	"testing"
)

func TestCleanProfile(t *testing.T) {
	got, err := CleanProfile(Profile{Name: "  Asha Traders ", Address: "1 MG Road\r\nBengaluru", GSTIN: "29abcde1234f1z5"})
	if err != nil {
		t.Fatal(err)
	}
	want := Profile{Name: "Asha Traders", Address: "1 MG Road\nBengaluru", StateCode: "29", GSTIN: "29ABCDE1234F1Z5"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if p, err := CleanProfile(Profile{}); err != nil || p != (Profile{}) {
		t.Errorf("everything may be empty: %+v, %v", p, err)
	}
	for name, bad := range map[string]Profile{
		"state not on the list":      {StateCode: "KA"},
		"gstin of the wrong shape":   {Name: "A", GSTIN: "12345"},
		"gstin without a name":       {GSTIN: "29ABCDE1234F1Z5"},
		"gstin from another state":   {Name: "A", StateCode: "27", GSTIN: "29ABCDE1234F1Z5"},
		"name too long":              {Name: strings.Repeat("a", 121)},
		"address too long":           {Address: strings.Repeat("a", 401)},
		"control character in name":  {Name: "A\x00B"},
		"line break inside the name": {Name: "A\nB"},
	} {
		if _, err := CleanProfile(bad); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
