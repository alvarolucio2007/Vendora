package domain_test

import (
	"errors"
	"testing"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

func TestOrderStatus_String(t *testing.T) {
	tests := []struct {
		name   string
		status domain.OrderStatus
		want   string
	}{
		{
			name:   "should return pending for StatusPending",
			status: domain.StatusPending,
			want:   "pending",
		},
		{
			name:   "should return paid for StatusPaid",
			status: domain.StatusPaid,
			want:   "paid",
		},
		{
			name:   "should return cancelled for StatusCancelled",
			status: domain.StatusCancelled,
			want:   "cancelled",
		},
		{
			name:   "should return failed for StatusFailed",
			status: domain.StatusFailed,
			want:   "failed",
		},
		{
			name:   "should return formatted status for unknown positive value",
			status: domain.OrderStatus(99),
			want:   "status(99)",
		},
		{
			name:   "should return formatted status for negative value",
			status: domain.OrderStatus(-1),
			want:   "status(-1)",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.status.String()
			if got != tt.want {
				t.Errorf("OrderStatus.String() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestToStatus(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		want    domain.OrderStatus
		wantErr bool
	}{
		// Casos válidos
		{
			name:    "should parse pending status",
			status:  "pending",
			want:    domain.StatusPending,
			wantErr: false,
		},
		{
			name:    "should parse paid status",
			status:  "paid",
			want:    domain.StatusPaid,
			wantErr: false,
		},
		{
			name:    "should parse cancelled status",
			status:  "cancelled",
			want:    domain.StatusCancelled,
			wantErr: false,
		},
		{
			name:    "should parse failed status",
			status:  "failed",
			want:    domain.StatusFailed,
			wantErr: false,
		},

		// Casos inválidos
		{
			name:    "shouldn't accept empty string",
			status:  "",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept whitespace-only string",
			status:  "   \t\n ",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept status with leading or trailing spaces",
			status:  " pending ",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept uppercase status",
			status:  "PENDING",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept capitalized status",
			status:  "Paid",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept British vs American spelling mismatch",
			status:  "canceled",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept unknown status string",
			status:  "shipped",
			want:    domain.StatusFailed,
			wantErr: true,
		},
		{
			name:    "shouldn't accept default String() fallback format",
			status:  "status(99)",
			want:    domain.StatusFailed,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotErr := domain.ToStatus(tt.status)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ToStatus() failed: %v", gotErr)
					return
				}
				if !errors.Is(gotErr, domain.InvalidStatusError) {
					t.Errorf("ToStatus() error = %v, want %v", gotErr, domain.InvalidStatusError)
				}
				if got != tt.want {
					t.Errorf("ToStatus() = %v, want %v", got, tt.want)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ToStatus() succeeded unexpectedly")
			}
			if got != tt.want {
				t.Errorf("ToStatus() = %v, want %v", got, tt.want)
			}
		})
	}
}
