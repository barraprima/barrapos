package staff

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/barraprima/barrapos/backend/internal/contracts"
	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/barraprima/barrapos/backend/internal/platform/ids"
)

type Shift struct {
	ID             string     `json:"id"`
	OutletID       string     `json:"outlet_id"`
	DeviceID       string     `json:"device_id"`
	MemberID       string     `json:"member_id"`
	MemberName     string     `json:"member_name"`
	OpenedAt       time.Time  `json:"opened_at"`
	OpeningCash    int64      `json:"opening_cash"`
	CashSales      int64      `json:"cash_sales"`
	PettyIn        int64      `json:"petty_in"`
	PettyOut       int64      `json:"petty_out"`
	ExpectedCash   int64      `json:"expected_cash"`
	ClosedAt       *time.Time `json:"closed_at,omitempty"`
	CountedCash    *int64     `json:"counted_cash,omitempty"`
	Variance       *int64     `json:"variance,omitempty"`
	VarianceReason string     `json:"variance_reason,omitempty"`
}

var (
	errShiftOpen = httpx.NewError(http.StatusConflict, "shift_open", "a shift is already open on this device")
	errNoShift   = httpx.NewError(http.StatusConflict, "no_open_shift", "open a shift first")
)

// OpenShift starts a shift for the signed-in cashier on this device.
func (s *Service) OpenShift(ctx context.Context, openingCash int64) (Shift, error) {
	dev, c, err := deviceAndCashier(ctx)
	if err != nil {
		return Shift{}, err
	}
	if openingCash < 0 {
		return Shift{}, httpx.BadRequest("opening_cash cannot be negative")
	}
	sh := Shift{ID: ids.New("shf"), OutletID: dev.OutletID, DeviceID: dev.ID, MemberID: c.MemberID, MemberName: c.Name,
		OpeningCash: openingCash, ExpectedCash: openingCash}
	err = s.pool.QueryRow(ctx, `
		insert into staff.shift (id, business_id, outlet_id, device_id, member_id, opening_cash)
		values ($1, $2, $3, $4, $5, $6) returning opened_at`,
		sh.ID, dev.BusinessID, dev.OutletID, dev.ID, c.MemberID, openingCash).Scan(&sh.OpenedAt)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Shift{}, errShiftOpen
	}
	return sh, err
}

// CurrentShift returns the open shift on this device with live totals.
func (s *Service) CurrentShift(ctx context.Context) (Shift, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return Shift{}, httpx.ErrUnauthorized
	}
	sh, err := s.loadOpen(ctx, s.pool, dev.ID, false)
	if err != nil {
		return Shift{}, err
	}
	err = s.fillCash(ctx, &sh)
	return sh, err
}

// OpenShiftID is used by the ledger to attach cash sales to the shift.
func (s *Service) OpenShiftID(ctx context.Context, deviceID string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `select id from staff.shift where device_id = $1 and closed_at is null`, deviceID).Scan(&id)
	if db.IsNoRows(err) {
		return "", errNoShift
	}
	return id, err
}

// CloseShift compares counted cash with expected cash. A difference needs
// a reason (mockup "Alasan selisih (wajib)").
// Unpaid bills at the outlet block closing; an owner or manager may close
// anyway (force) and the bills stay open for the next shift.
func (s *Service) CloseShift(ctx context.Context, counted int64, reason string, force bool) (Shift, error) {
	dev, cashier, err := deviceAndCashier(ctx)
	if err != nil {
		return Shift{}, err
	}
	if counted < 0 {
		return Shift{}, httpx.BadRequest("counted_cash cannot be negative")
	}
	if s.bills != nil && !(force && cashier.Manages()) {
		n, err := s.bills.OpenBillCount(ctx, dev.OutletID)
		if err != nil {
			return Shift{}, err
		}
		if n > 0 {
			return Shift{}, httpx.NewError(http.StatusConflict, "open_bills", fmt.Sprintf("%d bills are still unpaid", n))
		}
	}
	var out Shift
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		sh, err := s.loadOpen(ctx, tx, dev.ID, true)
		if err != nil {
			return err
		}
		if err := s.fillCash(ctx, &sh); err != nil {
			return err
		}
		variance := counted - sh.ExpectedCash
		if variance != 0 && reason == "" {
			return httpx.NewError(http.StatusUnprocessableEntity, "reason_required", "explain the cash difference")
		}
		now := time.Now().UTC()
		_, err = tx.Exec(ctx, `
			update staff.shift set closed_at = $2, expected_cash = $3, counted_cash = $4, variance = $5, variance_reason = $6
			where id = $1`, sh.ID, now, sh.ExpectedCash, counted, variance, reason)
		sh.ClosedAt, sh.CountedCash, sh.Variance, sh.VarianceReason = &now, &counted, &variance, reason
		out = sh
		return err
	})
	return out, err
}

func (s *Service) loadOpen(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, deviceID string, lock bool) (Shift, error) {
	sql := `select sh.id, sh.outlet_id, sh.device_id, sh.member_id, m.name, sh.opened_at, sh.opening_cash
		from staff.shift sh join staff.member m on m.id = sh.member_id
		where sh.device_id = $1 and sh.closed_at is null`
	if lock {
		sql += ` for update of sh`
	}
	var sh Shift
	err := q.QueryRow(ctx, sql, deviceID).Scan(&sh.ID, &sh.OutletID, &sh.DeviceID, &sh.MemberID, &sh.MemberName, &sh.OpenedAt, &sh.OpeningCash)
	if db.IsNoRows(err) {
		return Shift{}, errNoShift
	}
	return sh, err
}

// ListShifts lists recent shifts at outlets in the caller's scope.
func (s *Service) ListShifts(ctx context.Context, outletID string, limit int) ([]Shift, error) {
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
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		select sh.id, sh.outlet_id, sh.device_id, sh.member_id, m.name, sh.opened_at, sh.opening_cash,
		       coalesce(sh.expected_cash, 0), sh.closed_at, sh.counted_cash, sh.variance, coalesce(sh.variance_reason, '')
		from staff.shift sh join staff.member m on m.id = sh.member_id
		where sh.business_id = $1 and ($2::text[] is null or sh.outlet_id = any($2))
		order by sh.opened_at desc limit $3`, sc.BusinessID, filter, limit)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Shift, error) {
		var sh Shift
		err := r.Scan(&sh.ID, &sh.OutletID, &sh.DeviceID, &sh.MemberID, &sh.MemberName, &sh.OpenedAt, &sh.OpeningCash,
			&sh.ExpectedCash, &sh.ClosedAt, &sh.CountedCash, &sh.Variance, &sh.VarianceReason)
		return sh, err
	})
	if err != nil {
		return nil, err
	}
	// Closed shifts keep the expected cash stored at close; open ones are
	// computed live. Sales and petty cash are always read from the ledger.
	for i := range out {
		sh := &out[i]
		stored := sh.ExpectedCash
		if err := s.fillCash(ctx, sh); err != nil {
			return nil, err
		}
		if sh.ClosedAt != nil {
			sh.ExpectedCash = stored
		}
	}
	return out, nil
}

// fillCash sets cash sales, petty cash and expected cash from the ledger.
func (s *Service) fillCash(ctx context.Context, sh *Shift) error {
	var err error
	if sh.CashSales, err = s.cash.CashInShift(ctx, sh.ID); err != nil {
		return err
	}
	if sh.PettyIn, sh.PettyOut, err = s.cash.PettyInShift(ctx, sh.ID); err != nil {
		return err
	}
	sh.ExpectedCash = sh.OpeningCash + sh.CashSales + sh.PettyIn - sh.PettyOut
	return nil
}

func deviceAndCashier(ctx context.Context) (access.Device, access.Cashier, error) {
	dev, ok := access.DeviceFrom(ctx)
	if !ok {
		return access.Device{}, access.Cashier{}, httpx.ErrUnauthorized
	}
	c, ok := access.CashierFrom(ctx)
	if !ok {
		return access.Device{}, access.Cashier{}, access.ErrNoCashier
	}
	return dev, c, nil
}

// OnDeviceRetired closes a retired device's open shift without a cash
// count ("HP dilepas") and ends cashier sessions on it, so the shift does
// not stay open forever. Runs inside the device module's transaction.
func (s *Service) OnDeviceRetired(ctx context.Context, tx pgx.Tx, e contracts.DeviceRetired) error {
	if _, err := tx.Exec(ctx, `update staff.session set ended_at = now() where device_id = $1 and ended_at is null`, e.DeviceID); err != nil {
		return err
	}
	var id string
	var opening int64
	err := tx.QueryRow(ctx, `select id, opening_cash from staff.shift where device_id = $1 and closed_at is null`, e.DeviceID).Scan(&id, &opening)
	if db.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	sh := Shift{ID: id, OpeningCash: opening}
	if err := s.fillCash(ctx, &sh); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update staff.shift set closed_at = now(), expected_cash = $2, variance_reason = $3 where id = $1`,
		id, sh.ExpectedCash, "HP dilepas, kas belum dihitung")
	return err
}
