package postgres

import (
	"errors"

	"github.com/alvarolucio2007/vendora/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)
func translateError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		switch pgErr.Code {
		case "23505": // unique_violation
			switch pgErr.ConstraintName {
			case "idx_users_email_lower":
				return domain.ErrEmailAlreadyExists
			case "users_cpf_key":
				return domain.ErrCPFAlreadyExists
			}
		case  "23514":
			switch pgErr.ConstraintName{
				case "users_cpf_format":
					return domain.ErrInvalidCPF
			}
		}

	}
	return err
}
