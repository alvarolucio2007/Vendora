package domain_test

import (
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

func validPaymentAttempt() domain.PaymentAttempt {
	now := time.Now().UTC()
	id := uuid.New()
	return domain.PaymentAttempt{
		ID:              id,
		OrderID:         uuid.New(),
		IdempotencyKey:  uuid.New(),
		AmountCents:     29900,
		Status:          domain.PaymentAttemptPending,
		GatewayChargeID: "",
		FailureReason:   "",
		CreatedAt:       now,
		UpdatedAt:       &now,
	}
}

func TestPaymentAttempt_Validate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(p *domain.PaymentAttempt)
		wantErr error
	}{
		{
			name:    "valid pending attempt",
			mutate:  func(p *domain.PaymentAttempt) {},
			wantErr: nil,
		},
		{
			name:    "valid succeeded attempt",
			mutate:  func(p *domain.PaymentAttempt) { p.Status = domain.PaymentAttemptSucceeded },
			wantErr: nil,
		},
		{
			name:    "valid failed attempt",
			mutate:  func(p *domain.PaymentAttempt) { p.Status = domain.PaymentAttemptFailed },
			wantErr: nil,
		},
		{
			name:    "zero attempt ID",
			mutate:  func(p *domain.PaymentAttempt) { p.ID = uuid.Nil() },
			wantErr: domain.ErrInvalidPaymentAttempt,
		},
		{
			name:    "zero order ID",
			mutate:  func(p *domain.PaymentAttempt) { p.OrderID = uuid.Nil() },
			wantErr: domain.ErrInvalidPaymentAttempt,
		},
		{
			name:    "zero idempotency key",
			mutate:  func(p *domain.PaymentAttempt) { p.IdempotencyKey = uuid.Nil() },
			wantErr: domain.ErrInvalidPaymentAttempt,
		},
		{
			name:    "negative amount",
			mutate:  func(p *domain.PaymentAttempt) { p.AmountCents = -1 },
			wantErr: domain.ErrInvalidPaymentAttempt,
		},
		{
			name:    "zero amount allowed",
			mutate:  func(p *domain.PaymentAttempt) { p.AmountCents = 0 },
			wantErr: nil,
		},
		{
			name:    "invalid status",
			mutate:  func(p *domain.PaymentAttempt) { p.Status = domain.PaymentAttemptStatus("bogus") },
			wantErr: domain.ErrInvalidPaymentAttempt,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := validPaymentAttempt()
			tc.mutate(&p)

			err := p.Validate()
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Validate() error = %v, want %v", err, tc.wantErr)
			}
		})
	}
}

func TestPaymentAttemptStatus_String(t *testing.T) {
	tests := []struct {
		status domain.PaymentAttemptStatus
		want   string
	}{
		{status: domain.PaymentAttemptPending, want: "pending"},
		{status: domain.PaymentAttemptSucceeded, want: "succeeded"},
		{status: domain.PaymentAttemptFailed, want: "failed"},
	}

	for _, tc := range tests {
		t.Run(tc.want, func(t *testing.T) {
			if got := tc.status.String(); got != tc.want {
				t.Fatalf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPaymentAttemptStatus_IsValid(t *testing.T) {
	tests := []struct {
		name   string
		status domain.PaymentAttemptStatus
		want   bool
	}{
		{name: "pending", status: domain.PaymentAttemptPending, want: true},
		{name: "succeeded", status: domain.PaymentAttemptSucceeded, want: true},
		{name: "failed", status: domain.PaymentAttemptFailed, want: true},
		{name: "empty", status: "", want: false},
		{name: "unknown", status: domain.PaymentAttemptStatus("refunded"), want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.status.IsValid(); got != tc.want {
				t.Fatalf("IsValid() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestToPaymentAttemptStatus(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    domain.PaymentAttemptStatus
		wantErr error
	}{
		{name: "pending", raw: "pending", want: domain.PaymentAttemptPending, wantErr: nil},
		{name: "succeeded", raw: "succeeded", want: domain.PaymentAttemptSucceeded, wantErr: nil},
		{name: "failed", raw: "failed", want: domain.PaymentAttemptFailed, wantErr: nil},
		{name: "empty", raw: "", want: "", wantErr: domain.ErrInvalidPaymentAttemptStatus},
		{name: "uppercase", raw: "PENDING", want: "", wantErr: domain.ErrInvalidPaymentAttemptStatus},
		{name: "unknown", raw: "processing", want: "", wantErr: domain.ErrInvalidPaymentAttemptStatus},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := domain.ToPaymentAttemptStatus(tc.raw)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("ToPaymentAttemptStatus(%q) error = %v, want %v", tc.raw, err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("ToPaymentAttemptStatus(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestNewPendingPaymentAttempt(t *testing.T) {
	orderID := uuid.New()
	const amountCents int64 = 15000

	before := time.Now()
	got := domain.NewPendingPaymentAttempt(orderID, amountCents)
	after := time.Now()

	if got.ID == uuid.Nil() {
		t.Fatal("ID = uuid.Nil(), want non-zero UUIDv7")
	}
	if got.OrderID != orderID {
		t.Fatalf("OrderID = %v, want %v", got.OrderID, orderID)
	}
	if got.IdempotencyKey != orderID {
		t.Fatalf("IdempotencyKey = %v, want %v", got.IdempotencyKey, orderID)
	}
	if got.AmountCents != amountCents {
		t.Fatalf("AmountCents = %d, want %d", got.AmountCents, amountCents)
	}
	if got.Status != domain.PaymentAttemptPending {
		t.Fatalf("Status = %q, want %q", got.Status, domain.PaymentAttemptPending)
	}
	if got.CreatedAt.Before(before) || got.CreatedAt.After(after) {
		t.Fatalf("CreatedAt = %v, want between %v and %v", got.CreatedAt, before, after)
	}
	if got.UpdatedAt == nil {
		t.Fatal("UpdatedAt = nil, want non-nil timestamp")
	}
	if got.UpdatedAt.Before(before) || got.UpdatedAt.After(after) {
		t.Fatalf("UpdatedAt = %v, want between %v and %v", *got.UpdatedAt, before, after)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("Validate() unexpected error: %v", err)
	}
}
