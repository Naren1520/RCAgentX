// Package invoices issues an invoice for every payment and lets people read
// their own. Who the seller is and what tax applies are settings edited in
// the admin app. An invoice is a tax record: once issued it never changes.
package invoices

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// Kinds of document. A seller without a GST registration cannot issue a tax
// invoice, so people then get a plain receipt.
const (
	KindTaxInvoice = "tax_invoice"
	KindReceipt    = "receipt"
)

// Amounts is how a payment divides into the price before tax and the tax.
// Everything is in the currency's smallest unit.
type Amounts struct {
	Total   int `json:"total_minor"`
	Taxable int `json:"taxable_minor"`
	CGST    int `json:"cgst_minor"`
	SGST    int `json:"sgst_minor"`
	IGST    int `json:"igst_minor"`
}

// Split works out the tax inside a tax-inclusive total. rateBP is the GST
// rate in hundredths of a percent (1800 is 18%). Within the seller's state
// the tax is half central and half state GST; across states it is all
// integrated GST.
func Split(total, rateBP int, sameState bool) Amounts {
	if total <= 0 || rateBP <= 0 {
		return Amounts{Total: max(total, 0), Taxable: max(total, 0)}
	}
	// Rounded to the nearest unit.
	taxable := int((int64(total)*10000*2 + int64(10000+rateBP)) / (2 * int64(10000+rateBP)))
	tax := total - taxable
	if !sameState {
		return Amounts{Total: total, Taxable: taxable, IGST: tax}
	}
	// The two halves must be equal, so an odd unit stays in the price.
	if tax%2 != 0 {
		taxable++
		tax--
	}
	return Amounts{Total: total, Taxable: taxable, CGST: tax / 2, SGST: tax / 2}
}

var india = time.FixedZone("IST", 5*3600+30*60)

// FinancialYear is the Indian financial year (April to March) a moment falls
// in, written as its two years: 2627 for April 2026 to March 2027.
func FinancialYear(t time.Time) string {
	t = t.In(india)
	start := t.Year()
	if t.Month() < time.April {
		start--
	}
	return fmt.Sprintf("%02d%02d", start%100, (start+1)%100)
}

// Number builds an invoice number. GST allows at most 16 characters.
func Number(prefix, year string, sequence int) string {
	return fmt.Sprintf("%s/%s/%05d", prefix, year, sequence)
}

var (
	gstinPattern  = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)
	prefixPattern = regexp.MustCompile(`^[A-Z0-9]{1,5}$`)
)

// ValidState reports whether code is a GST state code (01 to 38, or 97 for
// "other territory").
func ValidState(code string) bool {
	if len(code) != 2 {
		return false
	}
	n, err := strconv.Atoi(code)
	return err == nil && ((n >= 1 && n <= 38) || n == 97)
}

// ValidGSTIN checks the shape of a GST registration number. Its first two
// digits are the state it was registered in.
func ValidGSTIN(gstin string) bool {
	return gstinPattern.MatchString(gstin) && ValidState(gstin[:2])
}
