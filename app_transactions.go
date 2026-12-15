package main

import (
	"kino/internal/db"
	"kino/internal/models"
)

// TxFilter is re-exported at the main package level so Wails generates
// the TypeScript type for it automatically.
type TxFilter = db.TxFilter

// TxPage is similarly re-exported.
type TxPage = db.TxPage

func (a *App) ListTransactions(filter TxFilter) (TxPage, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.requireDB(); err != nil {
		return TxPage{}, err
	}
	return a.db.ListTransactions(filter)
}

func (a *App) GetTransaction(id int64) (*models.Transaction, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.requireDB(); err != nil {
		return nil, err
	}
	return a.db.GetTransaction(id)
}

func (a *App) CreateTransaction(t models.Transaction) (models.Transaction, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.requireDB(); err != nil {
		return t, err
	}
	if err := a.db.CreateTransactionAndRecalc(&t); err != nil {
		return t, err
	}
	return t, nil
}

func (a *App) UpdateTransaction(t models.Transaction) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.requireDB(); err != nil {
		return err
	}
	return a.db.UpdateTransactionAndRecalc(&t)
}

func (a *App) DeleteTransaction(id int64) error {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if err := a.requireDB(); err != nil {
		return err
	}
	return a.db.DeleteTransactionAndRecalc(id)
}
