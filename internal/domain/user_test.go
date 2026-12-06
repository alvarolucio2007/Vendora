package domain_test

import (
	"testing"

	"github.com/alvarolucio2007/vendora/internal/domain"
)

func TestParseCPF(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		raw     string
		want    domain.CPF
		wantErr bool
	}{
		{
			name:    "should accept valid CPFs with punctuation",
			raw:     "870.671.238-01",
			want:    "87067123801",
			wantErr: false,
		}, {
			name:    "should accept valid CPFs without punctuation",
			raw:     "70350483833",
			want:    "70350483833",
			wantErr: false,
		}, {
			name:    "shouldn't accept CPFs of invalid length",
			raw:     "1",
			want:    "",
			wantErr: true,
		}, {
			name:    "shouldn't accept non-CPFs",
			raw:     "not a CPF",
			want:    "",
			wantErr: true,
		}, {
			name:    "shouldn't accept invalid CPFs with punctuation",
			raw:     "751.745.488-97", // this is invalid, correct would be 751.745.488-98
			want:    "",
			wantErr: true,
		}, {
			name:    "shouldn't accept invalid CPFs without punctuation",
			raw:     "33730818820", //this is invalid, correct would be 33730818821
			want:    "",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotErr := domain.ParseCPF(tt.raw)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ParseCPF() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ParseCPF() succeeded unexpectedly")
			}
			if got != tt.want {
				t.Errorf("ParseCPF() = %v, want %v", got, tt.want)
			}
		})
	}
}
