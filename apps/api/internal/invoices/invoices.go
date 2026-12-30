package invoices

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"rcagentx/packages/common/apperr"
	"rcagentx/packages/common/page"
)

// Party is the seller or the buyer as printed on an invoice.
type Party struct {
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	Address   string `json:"address"`
	StateCode string `json:"state_code"`
	GSTIN     string `json:"gstin"`
}

// Invoice is one issued invoice.
type Invoice struct {
	ID          string     `json:"id"`
	Number      string     `json:"number"`
	Kind        string     `json:"kind"`
	Description string     `json:"description"`
	PeriodStart *time.Time `json:"period_start"`
	PeriodEnd   *time.Time `json:"period_end"`
	Currency    string     `json:"currency"`
	Amounts
	GSTRatePercent float64   `json:"gst_rate_percent"`
	SAC            string    `json:"sac"`
	Seller         Party     `json:"seller"`
	Buyer          Party     `json:"buyer"`
	PaymentID      string    `json:"payment_id"`
	PaidAt         time.Time `json:"paid_at"`
	IssuedAt       time.Time `json:"issued_at"`
}

// Profile is what a person wants printed on their invoices.
type Profile struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	StateCode string `json:"state_code"`
	GSTIN     string `json:"gstin"`
}

// Charge is a payment that needs an invoice.
type Charge struct {
	UserID      string
	PaymentID   string
	ProviderRef string
	PlanID      string
	AmountMinor int
	Currency    string
	PaidAt      time.Time
	PeriodStart time.Time // zero when not known
	PeriodEnd   time.Time
}

type Service struct {
	db *pgxpool.Pool
}

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

// seller is the issuing business, from the settings.
type seller struct {
	Party
	RateBP int
	SAC    string
	Prefix string
}

func loadSeller(ctx context.Context, tx pgx.Tx) (seller, error) {
	rows, err := tx.Query(ctx, `select key, value from public.app_settings where key like 'invoice\_%'`)
	if err != nil {
		return seller{}, err
	}
	defer rows.Close()
	text := map[string]string{}
	rate := 0.0
	for rows.Next() {
		var key string
		var raw []byte
		if err := rows.Scan(&key, &raw); err != nil {
			return seller{}, err
		}
		if key == "invoice_gst_rate_percent" {
			_ = json.Unmarshal(raw, &rate)
			continue
		}
		var v string
		_ = json.Unmarshal(raw, &v)
		text[key] = strings.TrimSpace(v)
	}
	if err := rows.Err(); err != nil {
		return seller{}, err
	}
	s := seller{
		Party: Party{
			Name: text["invoice_seller_name"], Address: text["invoice_seller_address"],
			GSTIN: text["invoice_seller_gstin"], StateCode: text["invoice_seller_state"],
		},
		SAC: text["invoice_sac"], Prefix: text["invoice_prefix"],
	}
	// Settings are checked by the admin app; anything odd here is ignored
	// so a bad value cannot stop invoices being issued.
	if s.Name == "" {
		s.Name = "RCAgentX"
	}
	if !ValidGSTIN(s.GSTIN) {
		s.GSTIN = ""
	}
	if !ValidState(s.StateCode) {
		s.StateCode = ""
	}
	if s.GSTIN != "" {
		s.StateCode = s.GSTIN[:2] // a registration belongs to one state
	}
	if !prefixPattern.MatchString(s.Prefix) {
		s.Prefix = "RC"
	}
	if rate > 0 && rate <= 100 && !math.IsNaN(rate) {
		s.RateBP = int(math.Round(rate * 100))
	}
	return s, nil
}

// Issue creates the invoice for a payment. Calling it again for the same
// payment does nothing, so it is safe to call from every place that hears
// about a payment.
func (s *Service) Issue(ctx context.Context, c Charge) error {
	if uuid.Validate(c.UserID) != nil || c.PaymentID == "" || c.AmountMinor <= 0 {
		return nil
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// One at a time per payment, so a number is never used up for nothing.
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended($1, 0))`, "invoice:"+c.PaymentID); err != nil {
		return err
	}
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from public.invoices where payment_id = $1)`, c.PaymentID).Scan(&exists); err != nil {
		return err
	}
	if exists {
		return nil
	}

	sel, err := loadSeller(ctx, tx)
	if err != nil {
		return err
	}
	var buyer Party
	err = tx.QueryRow(ctx,
		`select coalesce(u.email, ''), coalesce(p.name, ''), coalesce(p.address, ''), coalesce(p.state_code, ''), coalesce(p.gstin, '')
		   from auth.users u left join public.billing_profiles p on p.user_id = u.id
		  where u.id = $1::uuid`, c.UserID).
		Scan(&buyer.Email, &buyer.Name, &buyer.Address, &buyer.StateCode, &buyer.GSTIN)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // the account is gone
	}
	if err != nil {
		return err
	}
	planName := c.PlanID
	_ = tx.QueryRow(ctx, `select name from public.plans where id = $1`, c.PlanID).Scan(&planName)

	kind, rateBP := KindReceipt, 0
	if sel.GSTIN != "" && sel.RateBP > 0 {
		kind, rateBP = KindTaxInvoice, sel.RateBP
	}
	// With no state on record for the buyer, the sale counts as made in the
	// seller's state.
	sameState := buyer.StateCode == "" || buyer.StateCode == sel.StateCode
	amounts := Split(c.AmountMinor, rateBP, sameState)

	series := sel.Prefix + "/" + FinancialYear(c.PaidAt)
	var sequence int
	err = tx.QueryRow(ctx,
		`insert into public.invoice_counters (series, last) values ($1, 1)
		 on conflict (series) do update set last = public.invoice_counters.last + 1
		 returning last`, series).Scan(&sequence)
	if err != nil {
		return err
	}
	if sequence > 99999 {
		return errors.New("invoice numbers for this year are used up; change the invoice prefix in the admin app")
	}

	sellerJSON, _ := json.Marshal(sel.Party)
	buyerJSON, _ := json.Marshal(buyer)
	var from, to *time.Time
	if !c.PeriodStart.IsZero() && !c.PeriodEnd.IsZero() {
		from, to = &c.PeriodStart, &c.PeriodEnd
	}
	sac := ""
	if kind == KindTaxInvoice {
		sac = sel.SAC
	}
	_, err = tx.Exec(ctx,
		`insert into public.invoices
		   (number, user_id, payment_id, provider_ref, kind, plan_id, description, period_start, period_end,
		    currency, total_minor, taxable_minor, cgst_minor, sgst_minor, igst_minor, gst_rate_percent, sac,
		    seller, buyer, paid_at)
		 values ($1, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20)`,
		Number(sel.Prefix, FinancialYear(c.PaidAt), sequence), c.UserID, c.PaymentID, c.ProviderRef, kind, c.PlanID,
		"RCAgentX "+planName+" plan, one month", from, to,
		c.Currency, amounts.Total, amounts.Taxable, amounts.CGST, amounts.SGST, amounts.IGST,
		float64(rateBP)/100, sac, sellerJSON, buyerJSON, c.PaidAt)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

const invoiceColumns = `id, number, kind, description, period_start, period_end, currency,
	total_minor, taxable_minor, cgst_minor, sgst_minor, igst_minor, gst_rate_percent::float8, sac,
	seller, buyer, payment_id, paid_at, issued_at`

func scanInvoice(row pgx.Row) (Invoice, error) {
	var inv Invoice
	var sellerJSON, buyerJSON []byte
	err := row.Scan(&inv.ID, &inv.Number, &inv.Kind, &inv.Description, &inv.PeriodStart, &inv.PeriodEnd, &inv.Currency,
		&inv.Total, &inv.Taxable, &inv.CGST, &inv.SGST, &inv.IGST, &inv.GSTRatePercent, &inv.SAC,
		&sellerJSON, &buyerJSON, &inv.PaymentID, &inv.PaidAt, &inv.IssuedAt)
	if err != nil {
		return Invoice{}, err
	}
	_ = json.Unmarshal(sellerJSON, &inv.Seller)
	_ = json.Unmarshal(buyerJSON, &inv.Buyer)
	return inv, nil
}

// List returns the person's invoices, newest first.
func (s *Service) List(ctx context.Context, userID string, req page.Request) ([]Invoice, *string, error) {
	var (
		rows pgx.Rows
		err  error
	)
	// One row more than asked for shows whether another page follows.
	if req.After.IsZero() {
		rows, err = s.db.Query(ctx,
			`select `+invoiceColumns+` from public.invoices where user_id = $1::uuid
			  order by issued_at desc, id desc limit $2`, userID, req.Limit+1)
	} else {
		rows, err = s.db.Query(ctx,
			`select `+invoiceColumns+` from public.invoices where user_id = $1::uuid
			    and (issued_at, id) < ($3, $4::uuid)
			  order by issued_at desc, id desc limit $2`, userID, req.Limit+1, req.After.At, req.After.ID)
	}
	if err != nil {
		return nil, nil, apperr.Internal(err)
	}
	defer rows.Close()
	out := []Invoice{}
	for rows.Next() {
		inv, err := scanInvoice(rows)
		if err != nil {
			return nil, nil, apperr.Internal(err)
		}
		out = append(out, inv)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, apperr.Internal(err)
	}
	out, next := page.Cut(out, req.Limit, func(inv Invoice) page.Cursor { return page.Cursor{At: inv.IssuedAt, ID: inv.ID} })
	return out, next, nil
}

// Get returns one of the person's own invoices. Someone else's invoice is
// reported exactly like one that does not exist.
func (s *Service) Get(ctx context.Context, userID, id string) (Invoice, error) {
	missing := apperr.NotFound("That invoice does not exist.")
	if uuid.Validate(id) != nil {
		return Invoice{}, missing
	}
	inv, err := scanInvoice(s.db.QueryRow(ctx,
		`select `+invoiceColumns+` from public.invoices where id = $1::uuid and user_id = $2::uuid`, id, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Invoice{}, missing
	}
	if err != nil {
		return Invoice{}, apperr.Internal(err)
	}
	return inv, nil
}

func (s *Service) Profile(ctx context.Context, userID string) (Profile, error) {
	var p Profile
	err := s.db.QueryRow(ctx,
		`select name, address, state_code, gstin from public.billing_profiles where user_id = $1::uuid`, userID).
		Scan(&p.Name, &p.Address, &p.StateCode, &p.GSTIN)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, apperr.Internal(err)
	}
	return p, nil
}

// CleanProfile checks billing details. Every field may be left empty.
func CleanProfile(p Profile) (Profile, error) {
	p.Name = strings.TrimSpace(p.Name)
	p.Address = strings.TrimSpace(strings.ReplaceAll(p.Address, "\r\n", "\n"))
	p.StateCode = strings.TrimSpace(p.StateCode)
	p.GSTIN = strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(p.GSTIN), " ", ""))
	switch {
	case utf8.RuneCountInString(p.Name) > 120:
		return Profile{}, apperr.Invalid("The name can be at most 120 characters.")
	case utf8.RuneCountInString(p.Address) > 400:
		return Profile{}, apperr.Invalid("The address can be at most 400 characters.")
	case hasControl(p.Name, false) || hasControl(p.Address, true):
		return Profile{}, apperr.Invalid("The name or address contains characters that cannot be printed.")
	case p.StateCode != "" && !ValidState(p.StateCode):
		return Profile{}, apperr.Invalid("Choose a state from the list.")
	case p.GSTIN != "" && !ValidGSTIN(p.GSTIN):
		return Profile{}, apperr.Invalid("That GSTIN is not valid. It has 15 characters, like 29ABCDE1234F1Z5.")
	case p.GSTIN != "" && p.Name == "":
		return Profile{}, apperr.Invalid("Enter the registered business name that goes with the GSTIN.")
	case p.GSTIN != "" && p.StateCode == "":
		p.StateCode = p.GSTIN[:2]
	case p.GSTIN != "" && p.StateCode != p.GSTIN[:2]:
		return Profile{}, apperr.Invalid("The GSTIN belongs to a different state from the one chosen.")
	}
	return p, nil
}

func hasControl(s string, allowNewline bool) bool {
	for _, r := range s {
		if r == '\n' && allowNewline {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	return false
}

// SaveProfile stores billing details. They are used on invoices issued from
// now on; invoices already issued keep what they said.
func (s *Service) SaveProfile(ctx context.Context, userID string, p Profile) (Profile, error) {
	p, err := CleanProfile(p)
	if err != nil {
		return Profile{}, err
	}
	_, err = s.db.Exec(ctx,
		`insert into public.billing_profiles (user_id, name, address, state_code, gstin)
		 values ($1::uuid, $2, $3, $4, $5)
		 on conflict (user_id) do update set name = excluded.name, address = excluded.address,
		   state_code = excluded.state_code, gstin = excluded.gstin, updated_at = now()`,
		userID, p.Name, p.Address, p.StateCode, p.GSTIN)
	if err != nil {
		return Profile{}, apperr.Internal(err)
	}
	return p, nil
}
