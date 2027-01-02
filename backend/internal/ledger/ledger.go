// Package ledger owns money entries: one append-only row per payment or
// cash sale, dated by the outlet's business day, plus daily summaries.
package ledger

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/bizday"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// Clock gives the time zone and cut-off of an outlet, or of the business
// when outletID is empty (business-scope static QRIS). Tenant implements it.
type Clock interface {
	DayClock(ctx context.Context, businessID, outletID string) (tz, cutoff string, err error)
}

// Shifts is implemented by the staff module.
type Shifts interface {
	OpenShiftID(ctx context.Context, deviceID string) (string, error)
}

type PaymentSettings interface {
	CashEnabled(context.Context, string, string) (bool, error)
}
type Service struct {
	methods PaymentSettings
	pool    *pgxpool.Pool
	clock   Clock
	shifts  Shifts
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, clock Clock, shifts Shifts, methods PaymentSettings) *Service {
	return &Service{methods: methods, pool: pool, clock: clock, shifts: shifts, now: time.Now}
}

type Entry struct {
	ID          string    `json:"id"`
	OutletID    string    `json:"outlet_id,omitempty"`
	BusinessDay string    `json:"business_day"`
	Method      string    `json:"method"`
	Kind        string    `json:"kind"`
	Amount      int64     `json:"amount"`
	PaymentID   string    `json:"payment_id,omitempty"`
	ShiftID     string    `json:"shift_id,omitempty"`
	MemberID    string    `json:"member_id,omitempty"`
	Issuer      string    `json:"issuer,omitempty"`
	Note        string    `json:"note,omitempty"`
	OrderID     string    `json:"order_id,omitempty"`
	OccurredAt  time.Time `json:"occurred_at"`
}

// OnPaymentConfirmed records a confirmed payment inside the payments
// module's transaction. Static payments carry no shift and no cashier;
// dynamic ones carry the shift and cashier that created the intent.
func (s *Service) OnPaymentConfirmed(ctx context.Context, tx pgx.Tx, e contracts.PaymentConfirmed) error {
	day, err := s.dayOf(ctx, e.BusinessID, e.OutletID, e.PaidAt)
	if err != nil {
		return err
	}
	return s.insert(ctx, tx, entryRow{
		id: ids.New("led"), businessID: e.BusinessID, outletID: e.OutletID, day: day,
		method: e.Source, amount: e.Amount, paymentID: e.PaymentID, issuer: e.Issuer, occurredAt: e.PaidAt,
		shiftID: e.ShiftID, memberID: e.MemberID, deviceID: e.DeviceID, note: e.Note, orderID: e.OrderRef,
	})
}

type CashSale struct {
	Amount          int64      `json:"amount"`
	Note            string     `json:"note"`
	ClientRequestID string     `json:"client_request_id"`
	OccurredAt      *time.Time `json:"occurred_at"` // when recorded offline; defaults to now
	// OrderID links a Pro order (set by the orders module, not by the client).
	OrderID string `json:"-"`
}

// RecordCashSale stores a cash sale from the device's open shift. It is
// idempotent on (device, client_request_id) so offline retries are safe.
func (s *Service) RecordCashSale(ctx context.Context, in CashSale) (Entry, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Entry{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return Entry{}, access.ErrNoCashier
	}
	if in.Amount <= 0 || in.Amount > 1_000_000_000 {
		return Entry{}, httpx.BadRequest("amount must be between 1 and 1.000.000.000")
	}
	if in.ClientRequestID == "" || len(in.ClientRequestID) > 64 {
		return Entry{}, httpx.BadRequest("client_request_id is required (max 64 characters)")
	}
	enabled, err := s.methods.CashEnabled(ctx, dev.BusinessID, dev.OutletID)
	if err != nil {
		return Entry{}, err
	}
	if !enabled {
		if prev, err := s.byClientRequest(ctx, dev.ID, in.ClientRequestID); err == nil {
			return prev, nil
		}
		return Entry{}, httpx.NewError(409, "payment_disabled", "Pembayaran tunai dinonaktifkan untuk outlet ini.")
	}
	shiftID, err := s.shifts.OpenShiftID(ctx, dev.ID)
	if err != nil {
		return Entry{}, err
	}
	at := s.now().UTC()
	if in.OccurredAt != nil && in.OccurredAt.Before(at) && at.Sub(*in.OccurredAt) < 48*time.Hour {
		at = in.OccurredAt.UTC()
	}
	day, err := s.dayOf(ctx, dev.BusinessID, dev.OutletID, at)
	if err != nil {
		return Entry{}, err
	}
	row := entryRow{id: ids.New("led"), businessID: dev.BusinessID, outletID: dev.OutletID, day: day, method: "cash",
		amount: in.Amount, shiftID: shiftID, memberID: cashier.MemberID, deviceID: dev.ID, note: in.Note,
		clientRequestID: in.ClientRequestID, occurredAt: at, orderID: in.OrderID}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error { return s.insert(ctx, tx, row) })
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		// Retry of a sale already stored: return the stored one.
		return s.byClientRequest(ctx, dev.ID, in.ClientRequestID)
	}
	if err != nil {
		return Entry{}, err
	}
	return row.entry(), nil
}

// CashInShift sums cash entries of a shift (used to close it).
func (s *Service) CashInShift(ctx context.Context, shiftID string) (int64, error) {
	var total int64
	err := s.pool.QueryRow(ctx, `select coalesce(sum(amount), 0) from ledger.entry where shift_id = $1 and method = 'cash'`, shiftID).Scan(&total)
	return total, err
}

// ShiftFeed lists entries for the device's outlet since the shift opened:
// its cash sales and every QRIS payment at the outlet, static included.
func (s *Service) ShiftFeed(ctx context.Context, since time.Time) ([]Entry, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	rows, err := s.pool.Query(ctx, selectEntries+` where outlet_id = $1 and occurred_at >= $2 order by occurred_at desc limit 500`,
		dev.OutletID, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

type ListFilter struct {
	OutletID string
	From, To time.Time // business days, inclusive
	Method   string
	Limit    int
}

// List returns entries in the caller's scope. Business-scope static QRIS
// (no outlet) is visible to owner and admin only.
func (s *Service) List(ctx context.Context, f ListFilter) ([]Entry, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	outlets, includeUnassigned, err := outletFilter(sc, f.OutletID)
	if err != nil {
		return nil, err
	}
	if f.Limit <= 0 || f.Limit > 1000 {
		f.Limit = 200
	}
	rows, err := s.pool.Query(ctx, selectEntries+`
		where business_id = $1
		  and (($2::text[] is null and (outlet_id is not null or $3)) or outlet_id = any($2) or (outlet_id is null and $3))
		  and business_day between $4 and $5
		  and ($6 = '' or method = $6)
		order by occurred_at desc limit $7`,
		sc.BusinessID, outlets, includeUnassigned, f.From, f.To, f.Method, f.Limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanEntry)
}

type SummaryRow struct {
	OutletID    string `json:"outlet_id"` // "" = business-scope static QRIS
	BusinessDay string `json:"business_day"`
	Method      string `json:"method"`
	Gross       int64  `json:"gross"`
	Count       int    `json:"count"`
}

// Summary reads the pre-aggregated daily table for the caller's scope.
func (s *Service) Summary(ctx context.Context, outletID string, from, to time.Time) ([]SummaryRow, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	outlets, includeUnassigned, err := outletFilter(sc, outletID)
	if err != nil {
		return nil, err
	}
	rows, err := s.pool.Query(ctx, `
		select outlet_key, to_char(business_day, 'YYYY-MM-DD'), method, gross, tx_count from ledger.daily_summary
		where business_id = $1
		  and (($2::text[] is null and (outlet_key <> '' or $3)) or outlet_key = any($2) or (outlet_key = '' and $3))
		  and business_day between $4 and $5
		order by business_day, outlet_key, method`, sc.BusinessID, outlets, includeUnassigned, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[SummaryRow])
}

// outletFilter maps scope + requested outlet onto query parameters.
// The special outlet id "unassigned" selects business-scope static QRIS.
func outletFilter(sc access.Scope, requested string) ([]string, bool, error) {
	switch {
	case requested == "unassigned":
		if !sc.IsAdmin() {
			return nil, false, access.ErrForbidden
		}
		return []string{}, true, nil
	case requested != "":
		if !sc.Allows(requested) {
			return nil, false, access.ErrForbidden
		}
		return []string{requested}, false, nil
	default:
		return sc.OutletFilter(), sc.IsAdmin(), nil
	}
}

func (s *Service) dayOf(ctx context.Context, businessID, outletID string, at time.Time) (time.Time, error) {
	tz, cutoff, err := s.clock.DayClock(ctx, businessID, outletID)
	if err != nil {
		return time.Time{}, err
	}
	return bizday.Of(at, tz, cutoff)
}

type entryRow struct {
	id, businessID, outletID               string
	day                                    time.Time
	method                                 string
	amount                                 int64
	paymentID, shiftID, memberID, deviceID string
	note, issuer, clientRequestID          string
	orderID                                string
	occurredAt                             time.Time
}

func (r entryRow) entry() Entry {
	return Entry{ID: r.id, OutletID: r.outletID, BusinessDay: r.day.Format("2006-01-02"), Method: r.method, Kind: "sale",
		Amount: r.amount, PaymentID: r.paymentID, ShiftID: r.shiftID, MemberID: r.memberID, Issuer: r.issuer,
		Note: r.note, OrderID: r.orderID, OccurredAt: r.occurredAt}
}

func (s *Service) insert(ctx context.Context, tx pgx.Tx, r entryRow) error {
	_, err := tx.Exec(ctx, `
		insert into ledger.entry (id, business_id, outlet_id, business_day, method, amount, payment_id, shift_id, member_id,
			device_id, note, issuer, client_request_id, occurred_at, order_id)
		values ($1, $2, nullif($3, ''), $4, $5, $6, nullif($7, ''), nullif($8, ''), nullif($9, ''),
			nullif($10, ''), $11, $12, nullif($13, ''), $14, nullif($15, ''))`,
		r.id, r.businessID, r.outletID, r.day, r.method, r.amount, r.paymentID, r.shiftID, r.memberID,
		r.deviceID, r.note, r.issuer, r.clientRequestID, r.occurredAt, r.orderID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		insert into ledger.daily_summary (business_id, outlet_key, business_day, method, gross, tx_count)
		values ($1, $2, $3, $4, $5, 1)
		on conflict (business_id, outlet_key, business_day, method)
		do update set gross = ledger.daily_summary.gross + excluded.gross, tx_count = ledger.daily_summary.tx_count + 1`,
		r.businessID, r.outletID, r.day, r.method, r.amount)
	return err
}

const selectEntries = `select id, coalesce(outlet_id, ''), to_char(business_day, 'YYYY-MM-DD'), method, kind, amount,
	coalesce(payment_id, ''), coalesce(shift_id, ''), coalesce(member_id, ''), issuer, note, coalesce(order_id, ''), occurred_at from ledger.entry`

func scanEntry(r pgx.CollectableRow) (Entry, error) {
	var e Entry
	err := r.Scan(&e.ID, &e.OutletID, &e.BusinessDay, &e.Method, &e.Kind, &e.Amount, &e.PaymentID, &e.ShiftID, &e.MemberID,
		&e.Issuer, &e.Note, &e.OrderID, &e.OccurredAt)
	return e, err
}

func (s *Service) byClientRequest(ctx context.Context, deviceID, clientRequestID string) (Entry, error) {
	rows, err := s.pool.Query(ctx, selectEntries+` where device_id = $1 and client_request_id = $2`, deviceID, clientRequestID)
	if err != nil {
		return Entry{}, err
	}
	e, err := pgx.CollectExactlyOneRow(rows, scanEntry)
	if err != nil {
		return Entry{}, httpx.NewError(http.StatusConflict, "conflict", "duplicate cash sale")
	}
	return e, nil
}
