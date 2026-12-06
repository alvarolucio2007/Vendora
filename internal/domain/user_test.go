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
		},
		{
			name:    "should accept valid CPFs without punctuation",
			raw:     "70350483833",
			want:    "70350483833",
			wantErr: false,
		},
		{
			name:    "should strip surrounding spaces and extra non-digit characters",
			raw:     "  870.671.238-01\n ",
			want:    "87067123801",
			wantErr: false,
		},
		{
			name:    "should accept valid CPF starting with zero",
			raw:     "015.163.928-09",
			want:    "01516392809",
			wantErr: false,
		},
		{
			name:    "should accept valid CPF where check digit calculation yields zero",
			raw:     "870.671.238-01",
			want:    "87067123801",
			wantErr: false,
		},

		// Casos inválidos
		{
			name:    "shouldn't accept CPFs of invalid length",
			raw:     "1",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept empty string",
			raw:     "",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept whitespace-only string",
			raw:     "   \t\n ",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept non-CPFs",
			raw:     "not a CPF",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept CPF with fewer than 11 digits",
			raw:     "870.671.238-0",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept CPF with more than 11 digits",
			raw:     "870.671.238-019",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept repeated digits",
			raw:     "000.000.000-00",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept another repeated-digit sequence",
			raw:     "11111111111",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept invalid CPFs with punctuation",
			raw:     "751.745.488-97", // this is invalid, correct would be 751.745.488-98
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept invalid CPFs without punctuation",
			raw:     "33730818820", // this is invalid, correct would be 33730818821
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept CPF with wrong first check digit",
			raw:     "870.671.238-11",
			want:    "",
			wantErr: true,
		},
		{
			name:    "shouldn't accept CPF with wrong second check digit",
			raw:     "870.671.238-02",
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

func TestParseEmail(t *testing.T) {
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		email   string
		want    domain.Email
		wantErr bool
	}{
		{
			name:    "should accept normal e-mails",
			email:   "test@gmail.com",
			want:    "test@gmail.com",
			wantErr: false,
		},
		{
			name:    "should trim leading and trailing whitespace",
			email:   "  user@example.com\n\t ",
			want:    "user@example.com",
			wantErr: false,
		},
		{
			name:    "should lowercase uppercase characters",
			email:   "User.Name+Tag@Example.COM",
			want:    "user.name+tag@example.com",
			wantErr: false,
		},
		{
			name:    "should accept subdomain email",
			email:   "admin@mail.corp.example.org",
			want:    "admin@mail.corp.example.org",
			wantErr: false,
		},
		{
			name:    "should accept plus addressing and dots in local part",
			email:   "first.last+newsletter@sub.domain.io",
			want:    "first.last+newsletter@sub.domain.io",
			wantErr: false,
		},

		{
			name:    "should not accept invalid e-mails",
			email:   "test at gmail.com",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept empty emails",
			email:   "",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept whitespace-only emails",
			email:   "   \t\n  ",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept missing @ symbol",
			email:   "testgmail.com",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept missing local part",
			email:   "@gmail.com",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept missing domain part",
			email:   "test@",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept multiple @ symbols",
			email:   "user@foo@bar.com",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept domain without dot",
			email:   "user@localhost",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept domain starting with dot",
			email:   "user@.example.com",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept domain ending with dot",
			email:   "user@example.com.",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept display name format",
			email:   "John Doe <john@example.com>",
			want:    "",
			wantErr: true,
		},
		{
			name:    "should not accept spaces inside address",
			email:   "user name@example.com",
			want:    "",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, gotErr := domain.ParseEmail(tt.email)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("ParseEmail() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("ParseEmail() succeeded unexpectedly")
			}
			if got != tt.want {
				t.Errorf("ParseEmail() = %v, want %v", got, tt.want)
			}
		})
	}
}
