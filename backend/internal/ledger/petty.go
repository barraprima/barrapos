package ledger

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

// PettyCategories are the reasons cash moves in or out of the drawer.
// The app shows them in Indonesian.
var PettyCategories = map[string]bool{
	"supplies":    true, // buying ingredients or supplies
	"operations":  true, // gas, parking, small running costs
	"owner_drop":  true, // cash taken to the owner
	"float_topup": true, // change added to the drawer
	"other":       true,
}

// CashMove is petty cash: money in or out of the drawer that is not a
// sale. It changes the expected cash of the shift, never sales totals.
type CashMove struct {
	ID         string    `json:"id"`
	Direction  string    `json:"direction"` // in or out
	Amount     int64     `json:"amount"`
	Category   string    `json:"category"`
	Note       string    `json:"note,omitempty"`
	MemberID   string    `json:"member_id"`
	ShiftID    string    `json:"shift_id"`
	OccurredAt time.Time `json:"occurred_at"`
}

type NewCashMove struct {
	Direction       string `json:"direction"`
	Amount          int64  `json:"amount"`
	Category        string `json:"category"`
	Note            string `json:"note"`
	ClientRequestID string `json:"client_request_id"`
}

// RecordCashMove stores petty cash in the device's open shift. Idempotent
// on (device, client_request_id).
func (s *Service) RecordCashMove(ctx context.Context, in NewCashMove) (CashMove, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return CashMove{}, httpx.ErrUnauthorized
	}
	cashier, ok := access.CashierFrom(ctx)
	if !ok {
		return CashMove{}, access.ErrNoCashier
	}
	if in.Direction != "in" && in.Direction != "out" {
		return CashMove{}, httpx.BadRequest("direction must be in or out")
	}
	if in.Amount <= 0 || in.Amount > 100_000_000 {
		return CashMove{}, httpx.BadRequest("amount must be between 1 and 100.000.000")
	}
	if _, ok := PettyCategories[in.Category]; !ok {
		return CashMove{}, httpx.BadRequest("category must be supplies, operations, owner_drop, float_topup or other")
	}
	in.Note = strings.TrimSpace(in.Note)
	if len(in.Note) > 200 || in.ClientRequestID == "" || len(in.ClientRequestID) > 64 {
		return CashMove{}, httpx.BadRequest("client_request_id is required; note max 200 characters")
	}
	shiftID, err := s.shifts.OpenShiftID(ctx, dev.ID)
	if err != nil {
		return CashMove{}, err
	}
	now := s.now().UTC()
	day, err := s.dayOf(ctx, dev.BusinessID, dev.OutletID, now)
	if err != nil {
		return CashMove{}, err
	}
	m := CashMove{ID: ids.New("csh"), Direction: in.Direction, Amount: in.Amount, Category: in.Category, Note: in.Note,
		MemberID: cashier.MemberID, ShiftID: shiftID, OccurredAt: now}
	_, err = s.pool.Exec(ctx, `
		insert into ledger.cash_move (id, business_id, outlet_id, business_day, shift_id, member_id, device_id, direction, amount, category, note, client_request_id, occurred_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
		m.ID, dev.BusinessID, dev.OutletID, day, shiftID, cashier.MemberID, dev.ID, m.Direction, m.Amount, m.Category, m.Note, in.ClientRequestID, now)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return s.cashMoveByRequest(ctx, dev.ID, in.ClientRequestID)
	}
	return m, err
}

const cashMoveCols = `id, direction, amount, category, note, member_id, shift_id, occurred_at`

func scanCashMove(r pgx.CollectableRow) (CashMove, error) {
	var m CashMove
	err := r.Scan(&m.ID, &m.Direction, &m.Amount, &m.Category, &m.Note, &m.MemberID, &m.ShiftID, &m.OccurredAt)
	return m, err
}

func (s *Service) cashMoveByRequest(ctx context.Context, deviceID, crid string) (CashMove, error) {
	rows, err := s.pool.Query(ctx, `select `+cashMoveCols+` from ledger.cash_move where device_id = $1 and client_request_id = $2`, deviceID, crid)
	if err != nil {
		return CashMove{}, err
	}
	m, err := pgx.CollectExactlyOneRow(rows, scanCashMove)
	if err != nil {
		return CashMove{}, httpx.NewError(http.StatusConflict, "conflict", "duplicate petty cash")
	}
	return m, nil
}

// CashMovesInShift lists the petty cash of a shift, newest first.
func (s *Service) CashMovesInShift(ctx context.Context, shiftID string) ([]CashMove, error) {
	rows, err := s.pool.Query(ctx, `select `+cashMoveCols+` from ledger.cash_move where shift_id = $1 order by occurred_at desc`, shiftID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCashMove)
}

// PettyInCurrentShift lists petty cash of the device's open shift.
func (s *Service) PettyInCurrentShift(ctx context.Context) ([]CashMove, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return nil, httpx.ErrUnauthorized
	}
	shiftID, err := s.shifts.OpenShiftID(ctx, dev.ID)
	if err != nil {
		return nil, err
	}
	return s.CashMovesInShift(ctx, shiftID)
}

// PettyInShift sums petty cash in and out of a shift.
func (s *Service) PettyInShift(ctx context.Context, shiftID string) (in, out int64, err error) {
	err = s.pool.QueryRow(ctx, `
		select coalesce(sum(amount) filter (where direction = 'in'), 0), coalesce(sum(amount) filter (where direction = 'out'), 0)
		from ledger.cash_move where shift_id = $1`, shiftID).Scan(&in, &out)
	return in, out, err
}

// PettyCash lists petty cash for the portal, in the caller's scope.
func (s *Service) PettyCash(ctx context.Context, outletID string, from, to time.Time) ([]CashMove, error) {
	sc, err := access.MustScope(ctx)
	if err != nil {
		return nil, err
	}
	filter := sc.OutletFilter()
	if outletID != "" {
		if !sc.Allows(outletID) {
			return nil, access.ErrForbidden
		}
		filter = []string{outletID}
	}
	rows, err := s.pool.Query(ctx, `select `+cashMoveCols+` from ledger.cash_move
		where business_id = $1 and ($2::text[] is null or outlet_id = any($2)) and business_day between $3 and $4
		order by occurred_at desc limit 500`, sc.BusinessID, filter, from, to)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanCashMove)
}

// OutletDay is the app's Ringkasan: today at this outlet, for owners and
// managers signed in on the POS.
type OutletDay struct {
	BusinessDay string       `json:"business_day"`
	Methods     []SummaryRow `json:"methods"`
	Gross       int64        `json:"gross"`
	Count       int          `json:"count"`
	PettyIn     int64        `json:"petty_in"`
	PettyOut    int64        `json:"petty_out"`
	Days        []DayTotal   `json:"days"` // last 7 business days, oldest first
}

type DayTotal struct {
	BusinessDay string `json:"business_day"`
	Gross       int64  `json:"gross"`
	Count       int    `json:"count"`
}

var errManagersOnly = httpx.NewError(http.StatusForbidden, "managers_only", "only owners and managers see the summary")

func (s *Service) OutletToday(ctx context.Context) (OutletDay, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return OutletDay{}, httpx.ErrUnauthorized
	}
	c, ok := access.CashierFrom(ctx)
	if !ok {
		return OutletDay{}, access.ErrNoCashier
	}
	if !c.Manages() {
		return OutletDay{}, errManagersOnly
	}
	day, err := s.dayOf(ctx, dev.BusinessID, dev.OutletID, s.now())
	if err != nil {
		return OutletDay{}, err
	}
	out := OutletDay{BusinessDay: day.Format(time.DateOnly), Methods: []SummaryRow{}, Days: []DayTotal{}}
	rows, err := s.pool.Query(ctx, `
		select outlet_key, to_char(business_day, 'YYYY-MM-DD'), method, gross, tx_count from ledger.daily_summary
		where business_id = $1 and outlet_key = $2 and business_day = $3 order by gross desc`, dev.BusinessID, dev.OutletID, day)
	if err != nil {
		return OutletDay{}, err
	}
	if out.Methods, err = pgx.CollectRows(rows, pgx.RowToStructByPos[SummaryRow]); err != nil {
		return OutletDay{}, err
	}
	for _, m := range out.Methods {
		out.Gross += m.Gross
		out.Count += m.Count
	}
	rows, err = s.pool.Query(ctx, `
		select to_char(d, 'YYYY-MM-DD'), coalesce(sum(gross), 0), coalesce(sum(tx_count), 0)::int
		from generate_series($3::date - 6, $3::date, interval '1 day') d
		left join ledger.daily_summary ds on ds.business_id = $1 and ds.outlet_key = $2 and ds.business_day = d
		group by d order by d`, dev.BusinessID, dev.OutletID, day)
	if err != nil {
		return OutletDay{}, err
	}
	if out.Days, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DayTotal]); err != nil {
		return OutletDay{}, err
	}
	err = s.pool.QueryRow(ctx, `
		select coalesce(sum(amount) filter (where direction = 'in'), 0), coalesce(sum(amount) filter (where direction = 'out'), 0)
		from ledger.cash_move where outlet_id = $1 and business_day = $2`, dev.OutletID, day).Scan(&out.PettyIn, &out.PettyOut)
	return out, err
}
