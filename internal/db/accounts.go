package db

import (
	"database/sql"
	"fmt"
	"time"

	"kino/internal/models"
)

func (db *DB) ListAccounts() ([]models.Account, error) {
	return db.listAccounts(false)
}

func (db *DB) listAccounts(includeHidden bool) ([]models.Account, error) {
	q := `SELECT id, name, type, institution, balance_cents, opening_balance_cents, currency,
	             is_hidden, sort_order, last_synced_at, created_at, updated_at
	      FROM accounts`
	if !includeHidden {
		q += ` WHERE is_hidden = 0`
	}
	q += ` ORDER BY sort_order, id`

	rows, err := db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Account
	for rows.Next() {
		a, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (db *DB) GetAccount(id int64) (*models.Account, error) {
	row := db.QueryRow(`
		SELECT id, name, type, institution, balance_cents, opening_balance_cents, currency,
		       is_hidden, sort_order, last_synced_at, created_at, updated_at
		FROM accounts WHERE id = ?
	`, id)

	a, err := scanAccount(row)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (db *DB) CreateAccount(a *models.Account) error {
	if a.Currency == "" {
		a.Currency = "USD"
	}
	// Preserve backward compatibility for callers that populate BalanceCents
	// without setting OpeningBalanceCents when creating a new account.
	if a.OpeningBalanceCents == 0 && a.BalanceCents != 0 {
		a.OpeningBalanceCents = a.BalanceCents
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("create account: %w", err)
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		INSERT INTO accounts(name, type, institution, balance_cents, opening_balance_cents, currency, is_hidden, sort_order)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, a.Name, a.Type, a.Institution, a.OpeningBalanceCents, a.OpeningBalanceCents, a.Currency, a.IsHidden, a.SortOrder)
	if err != nil {
		return fmt.Errorf("create account: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := recalcBalance(tx, id); err != nil {
		return fmt.Errorf("create account recalc: %w", err)
	}
	var balanceCents int64
	if err := tx.QueryRow(`SELECT balance_cents FROM accounts WHERE id = ?`, id).Scan(&balanceCents); err != nil {
		return fmt.Errorf("create account read balance: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("create account commit: %w", err)
	}

	a.ID = id
	a.BalanceCents = balanceCents
	a.CreatedAt = time.Now().UTC()
	a.UpdatedAt = a.CreatedAt
	return nil
}

func (db *DB) UpdateAccount(a *models.Account) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	res, err := tx.Exec(`
		UPDATE accounts SET
			name = ?, type = ?, institution = ?, opening_balance_cents = ?,
			currency = ?, is_hidden = ?, sort_order = ?,
			updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
		WHERE id = ?
	`, a.Name, a.Type, a.Institution, a.OpeningBalanceCents,
		a.Currency, a.IsHidden, a.SortOrder, a.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("account not found")
	}
	if err := recalcBalance(tx, a.ID); err != nil {
		return err
	}
	var balanceCents int64
	if err := tx.QueryRow(`SELECT balance_cents FROM accounts WHERE id = ?`, a.ID).Scan(&balanceCents); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	a.BalanceCents = balanceCents
	return nil
}

func (db *DB) DeleteAccount(id int64) error {
	res, err := db.Exec(`DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("account not found")
	}
	return nil
}

// RecalcBalance recomputes and stores an account's balance from its opening balance and transactions.
func (db *DB) RecalcBalance(accountID int64) error {
	return recalcBalance(db, accountID)
}

func recalcBalance(q interface {
	Exec(string, ...any) (sql.Result, error)
}, accountID int64) error {
	_, err := q.Exec(`
		UPDATE accounts SET
			balance_cents = opening_balance_cents + COALESCE(
				(SELECT SUM(amount_cents) FROM transactions WHERE account_id = ?),
				0
			),
			updated_at = strftime('%Y-%m-%dT%H:%M:%fZ','now')
		WHERE id = ?
	`, accountID, accountID)
	return err
}

func scanAccount(s scanner) (models.Account, error) {
	var a models.Account
	var lastSynced sql.NullString
	var createdAt, updatedAt string

	err := s.Scan(
		&a.ID, &a.Name, &a.Type, &a.Institution, &a.BalanceCents, &a.OpeningBalanceCents,
		&a.Currency, &a.IsHidden, &a.SortOrder, &lastSynced,
		&createdAt, &updatedAt,
	)
	if err != nil {
		return a, err
	}

	if lastSynced.Valid {
		t := parseTime(lastSynced.String)
		a.LastSyncedAt = &t
	}
	a.CreatedAt = parseTime(createdAt)
	a.UpdatedAt = parseTime(updatedAt)
	return a, nil
}
