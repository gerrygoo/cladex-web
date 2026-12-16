package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gerrygoo/cladex-web/internal/money"
)

// BankBalanceStaleDays is how old a saldo en bancos can be before the flujo de efectivo
// marks it desactualizado: more than this many days.
const BankBalanceStaleDays = 7

// ErrBankBalance is a saldo en bancos with a moneda other than MXN or USD, or a day that
// isn't one.
var ErrBankBalance = errors.New("store: bad bank balance")

// BankBalance is the total in the bank accounts of one moneda on a day, as an admin typed
// it (#95). Every one typed is kept; a moneda's current one is its latest.
type BankBalance struct {
	ID            int64
	Moneda        string
	Amount        money.Centavos
	AsOf          string
	CreatedByName string
	CreatedAt     string
}

// Stale reports whether the balance is more than BankBalanceStaleDays old on today.
func (b BankBalance) Stale(today string) bool {
	t, err1 := time.Parse("2006-01-02", today)
	d, err2 := time.Parse("2006-01-02", b.AsOf)
	return err1 == nil && err2 == nil && t.Sub(d) > BankBalanceStaleDays*24*time.Hour
}

// RecordBankBalance adds a saldo en bancos for moneda (MXN or USD) on day asOf.
func (s *Store) RecordBankBalance(ctx context.Context, moneda string, amount money.Centavos, asOf string, userID int64) error {
	if moneda != "MXN" && moneda != "USD" {
		return ErrBankBalance
	}
	if _, err := time.Parse("2006-01-02", asOf); err != nil {
		return ErrBankBalance
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO bank_balances (moneda, amount, as_of, created_by) VALUES (?, ?, ?, ?)`,
		moneda, amount, asOf, userID); err != nil {
		return fmt.Errorf("store: record bank balance: %w", err)
	}
	return nil
}

// BankBalances is every saldo en bancos typed, latest first.
func (s *Store) BankBalances(ctx context.Context) ([]BankBalance, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT b.id, b.moneda, b.amount, b.as_of, u.name, b.created_at
		FROM bank_balances b JOIN users u ON u.id = b.created_by
		ORDER BY b.as_of DESC, b.id DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: bank balances: %w", err)
	}
	defer rows.Close()
	var out []BankBalance
	for rows.Next() {
		var b BankBalance
		if err := rows.Scan(&b.ID, &b.Moneda, &b.Amount, &b.AsOf, &b.CreatedByName, &b.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: bank balances: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// CurrentBankBalances is each moneda's latest saldo en bancos, from the history (latest
// first); a moneda never typed is missing.
func CurrentBankBalances(history []BankBalance) map[string]BankBalance {
	out := map[string]BankBalance{}
	for _, b := range history {
		if _, ok := out[b.Moneda]; !ok {
			out[b.Moneda] = b
		}
	}
	return out
}
