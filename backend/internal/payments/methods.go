package payments

import (
	"context"
	"net/http"
	"slices"
	"sort"

	"github.com/barraprima/barrapos/backend/internal/platform/access"
	"github.com/barraprima/barrapos/backend/internal/platform/db"
	"github.com/barraprima/barrapos/backend/internal/platform/httpx"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"
)

type Methods struct {
	Cash     bool  `json:"cash"`
	Dynamic  bool  `json:"qris_dynamic"`
	Revision int64 `json:"revision"`
}

func (a *Accounts) methods(ctx context.Context, business, outlet string) (Methods, error) {
	var m Methods
	err := a.pool.QueryRow(ctx, "select cash,qris_dynamic,revision from payments.outlet_methods where business_id=$1 and outlet_id=$2", business, outlet).Scan(&m.Cash, &m.Dynamic, &m.Revision)
	if db.IsNoRows(err) {
		return Methods{Cash: true, Dynamic: true}, nil
	}
	return m, err
}

func (a *Accounts) CashEnabled(ctx context.Context, business, outlet string) (bool, error) {
	m, err := a.methods(ctx, business, outlet)
	return m.Cash, err
}

// Device settings describe usable methods, not pending provider connections.
func (s *Intents) DeviceMethods(ctx context.Context, business, outlet, settlement string) (Methods, error) {
	m, err := s.accounts.methods(ctx, business, outlet)
	if err != nil || !m.Dynamic {
		return m, err
	}
	m.Dynamic, err = s.dynamicReady(ctx, business, outlet, settlement)
	return m, err
}

func (s *Intents) dynamicReady(ctx context.Context, business, outlet, settlement string) (bool, error) {
	provider := ""
	err := s.pool.QueryRow(ctx, `select provider from payments.provider_account where business_id=$1 and disabled_at is null
 and (outlet_id=$2 or (outlet_id is null and $3='central')) order by outlet_id nulls last limit 1`, business, outlet, settlement).Scan(&provider)
	if db.IsNoRows(err) {
		provider = s.fallback
	} else if err != nil {
		return false, err
	}
	_, ok := s.providers[provider].(DynamicQRProvider)
	return ok, nil
}

var changed = httpx.NewError(http.StatusConflict, "methods_changed", "Pengaturan berubah. Muat ulang dan periksa kembali.")

func (s *Intents) saveMethods(c echo.Context) error {
	ctx := c.Request().Context()
	sc, err := access.RequireAdmin(ctx)
	if err != nil {
		return err
	}
	id := c.Param("outlet_id")
	o, err := s.accounts.outlets.LookupPaymentOutlet(ctx, id)
	if err != nil {
		return err
	}
	if o.BusinessID != sc.BusinessID {
		return access.ErrForbidden
	}
	var in struct {
		Cash     *bool  `json:"cash"`
		Dynamic  *bool  `json:"qris_dynamic"`
		Revision *int64 `json:"revision"`
		// Only changed shared sticker assignments for this outlet.
		Stickers map[string]bool `json:"stickers"`
	}
	if c.Bind(&in) != nil || in.Cash == nil || in.Dynamic == nil || in.Revision == nil || *in.Revision < 0 || len(in.Stickers) > 100 {
		return httpx.BadRequest("Periksa pengaturan pembayaran.")
	}
	if !*in.Cash {
		ready, err := s.dynamicReady(ctx, sc.BusinessID, id, o.SettlementMode)
		if err != nil {
			return err
		}
		if !*in.Dynamic || !ready {
			return httpx.BadRequest("Aktifkan tunai atau QRIS dinamis yang sudah terhubung.")
		}
	}
	if len(in.Stickers) > 0 && o.SettlementMode != "central" {
		return httpx.BadRequest("Stiker bisnis hanya untuk outlet dengan rekening pusat.")
	}
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		args := []any{id, sc.BusinessID, *in.Cash, *in.Dynamic, sc.UserID}
		query := `insert into payments.outlet_methods(outlet_id,business_id,cash,qris_dynamic,updated_by,revision)
 values($1,$2,$3,$4,$5,1) on conflict do nothing`
		if *in.Revision != 0 {
			query = `update payments.outlet_methods set cash=$3,qris_dynamic=$4,updated_by=$5,updated_at=now(),revision=revision+1 where outlet_id=$1 and business_id=$2 and revision=$6`
			args = append(args, *in.Revision)
		}
		tag, err := tx.Exec(ctx, query, args...)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return changed
		}
		keys := make([]string, 0, len(in.Stickers))
		for key := range in.Stickers {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			var targets []string
			err = tx.QueryRow(ctx, `select announce_outlet_ids from payments.static_qr where id=$1 and business_id=$2 and scope='business' for update`, key, sc.BusinessID).Scan(&targets)
			if db.IsNoRows(err) {
				return httpx.ErrNotFound
			}
			if err != nil {
				return err
			}
			if in.Stickers[key] {
				if !slices.Contains(targets, id) {
					targets = append(targets, id)
				}
			} else {
				targets = slices.DeleteFunc(targets, func(v string) bool { return v == id })
			}
			if len(targets) == 0 {
				return httpx.BadRequest("Pilih outlet penerima lain dahulu untuk stiker bisnis ini.")
			}
			if _, err = tx.Exec(ctx, `update payments.static_qr set announce_outlet_ids=$1 where id=$2 and business_id=$3`, targets, key, sc.BusinessID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
