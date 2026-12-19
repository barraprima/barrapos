// Package contracts holds the events modules exchange. A module publishes
// an event inside its own transaction; subscribers turn it into jobs.
// Payloads carry everything a subscriber needs, so no module has to read
// another module's tables. The same payloads can later travel over NATS,
// SQS or Kafka without changes.
package contracts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// PaymentConfirmed is published once per provider transaction.
type PaymentConfirmed struct {
	PaymentID         string    `json:"payment_id"`
	BusinessID        string    `json:"business_id"`
	OutletID          string    `json:"outlet_id,omitempty"` // empty for business-scope static QRIS
	AnnounceOutletIDs []string  `json:"announce_outlet_ids"`
	Source            string    `json:"source"` // qris_static, qris_dynamic, ewallet
	Amount            int64     `json:"amount"`
	Issuer            string    `json:"issuer,omitempty"`
	PaidAt            time.Time `json:"paid_at"`
	OrderRef          string    `json:"order_ref,omitempty"`
	// Set for dynamic QRIS: the intent the cashier created on a device.
	IntentID string `json:"intent_id,omitempty"`
	DeviceID string `json:"device_id,omitempty"`
	MemberID string `json:"member_id,omitempty"`
	ShiftID  string `json:"shift_id,omitempty"`
	Note     string `json:"note,omitempty"`
}

// BusinessCreated is published when someone creates a business.
type BusinessCreated struct {
	BusinessID  string `json:"business_id"`
	OwnerUserID string `json:"owner_user_id"`
}

// BusinessCreatedHandler is called inside the publishing transaction.
type BusinessCreatedHandler func(ctx context.Context, tx pgx.Tx, e BusinessCreated) error

// PaymentConfirmedHandler is called inside the publishing transaction.
type PaymentConfirmedHandler func(ctx context.Context, tx pgx.Tx, e PaymentConfirmed) error

// DeviceRetired is published when a device is revoked: by the owner, or
// because its app installation logged in at another outlet.
type DeviceRetired struct {
	DeviceID string `json:"device_id"`
	Reason   string `json:"reason"` // "revoked" or "moved"
}

// DeviceRetiredHandler is called inside the publishing transaction.
type DeviceRetiredHandler func(ctx context.Context, tx pgx.Tx, e DeviceRetired) error

// AccessChanged is published when a person loses access or credentials
// change (password reset, disabled, moved outlets). BusinessID "" means
// every business.
type AccessChanged struct {
	UserID     string `json:"user_id"`
	BusinessID string `json:"business_id,omitempty"`
}

// AccessChangedHandler is called inside the publishing transaction.
type AccessChangedHandler func(ctx context.Context, tx pgx.Tx, e AccessChanged) error
