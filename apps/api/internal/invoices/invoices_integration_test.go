package invoices

import (
	"context"
	"fmt"
	"testing"
	"time"

	"rcagentx/packages/common/dbtest"
	"rcagentx/packages/common/page"
)

func TestIntegrationIssueIsSafeToRepeatAndListPagesNewestFirst(t *testing.T) {
	pool := dbtest.Open(t)
	svc := NewService(pool)
	ctx := context.Background()
	me, someoneElse := dbtest.NewUser(t, pool), dbtest.NewUser(t, pool)

	paid := time.Now().Add(-time.Hour)
	for i := range 5 {
		c := Charge{UserID: me, PaymentID: fmt.Sprintf("pay_%s%d", me[:8], i), ProviderRef: "sub_it", PlanID: "pro",
			AmountMinor: 49900, Currency: "INR", PaidAt: paid.Add(time.Duration(i) * time.Minute)}
		// Hearing about a payment twice must make one invoice.
		for range 2 {
			if err := svc.Issue(ctx, c); err != nil {
				t.Fatalf("issue %d: %v", i, err)
			}
		}
	}
	if err := svc.Issue(ctx, Charge{UserID: someoneElse, PaymentID: "pay_" + someoneElse[:8], PlanID: "pro", AmountMinor: 100, Currency: "INR", PaidAt: paid}); err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	var issued []time.Time
	req := page.Request{Limit: 2}
	for pages := 0; ; pages++ {
		if pages > 5 {
			t.Fatal("paging never ended")
		}
		list, next, err := svc.List(ctx, me, req)
		if err != nil {
			t.Fatal(err)
		}
		for _, inv := range list {
			if seen[inv.ID] {
				t.Fatalf("invoice %s was returned twice", inv.Number)
			}
			seen[inv.ID] = true
			issued = append(issued, inv.IssuedAt)
		}
		if next == nil {
			break
		}
		after, err := page.Decode(*next)
		if err != nil {
			t.Fatal(err)
		}
		req.After = after
	}
	if len(issued) != 5 {
		t.Fatalf("saw %d invoices, want my 5 and nobody else's", len(issued))
	}
	for i := 1; i < len(issued); i++ {
		if issued[i].After(issued[i-1]) {
			t.Fatalf("invoices are not newest first: %v", issued)
		}
	}
}
