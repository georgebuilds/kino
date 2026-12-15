package models

import (
	"bytes"
	"encoding/json"
	"strings"
	"time"
)

// flexTime accepts both RFC 3339 timestamps and YYYY-MM-DD calendar date strings
// during JSON decoding while preserving standard time.Time fields on models.
type flexTime time.Time

func (ft *flexTime) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*ft = flexTime{}
		return nil
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return err
	}
	s = strings.TrimSpace(s)
	if s == "" {
		*ft = flexTime{}
		return nil
	}
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		*ft = flexTime(t)
		return nil
	}
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return err
	}
	*ft = flexTime(t)
	return nil
}

// All monetary values are stored in cents (int64) to avoid floating-point drift.
// Negative = money out, positive = money in, from the user's perspective.

type AccountType string

const (
	AccountChecking   AccountType = "checking"
	AccountSavings    AccountType = "savings"
	AccountCreditCard AccountType = "credit_card"
	AccountInvestment AccountType = "investment"
	AccountLoan       AccountType = "loan"
	AccountCrypto     AccountType = "crypto"
	AccountCash       AccountType = "cash"
	AccountOther      AccountType = "other"
)

type Account struct {
	ID                  int64       `json:"id"`
	Name                string      `json:"name"`
	Type                AccountType `json:"type"`
	Institution         string      `json:"institution"`
	BalanceCents        int64       `json:"balanceCents"`
	OpeningBalanceCents int64       `json:"openingBalanceCents"`
	Currency            string      `json:"currency"`
	IsHidden            bool        `json:"isHidden"`
	SortOrder           int         `json:"sortOrder"`
	LastSyncedAt        *time.Time  `json:"lastSyncedAt"`
	CreatedAt           time.Time   `json:"createdAt"`
	UpdatedAt           time.Time   `json:"updatedAt"`
}

// ─────────────────────────────────────────────────────────────────────────────

type Transaction struct {
	ID              int64      `json:"id"`
	AccountID       int64      `json:"accountId"`
	Date            time.Time  `json:"date"`
	AmountCents     int64      `json:"amountCents"`
	Payee           string     `json:"payee"`
	PayeeNormalized string     `json:"payeeNormalized"`
	Notes           string     `json:"notes"`
	CategoryID      *int64     `json:"categoryId"`
	IsTransfer      bool       `json:"isTransfer"`
	TransferPairID  *int64     `json:"transferPairId"`
	IsReconciled    bool       `json:"isReconciled"`
	ImportHash      string     `json:"importHash"`
	ImportSource    string     `json:"importSource"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

func (t *Transaction) UnmarshalJSON(data []byte) error {
	type alias Transaction
	aux := struct {
		Date      flexTime `json:"date"`
		CreatedAt flexTime `json:"createdAt"`
		UpdatedAt flexTime `json:"updatedAt"`
		*alias
	}{
		alias: (*alias)(t),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	t.Date = time.Time(aux.Date)
	t.CreatedAt = time.Time(aux.CreatedAt)
	t.UpdatedAt = time.Time(aux.UpdatedAt)
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────

type Category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	ParentID  *int64 `json:"parentId"`
	Color     string `json:"color"`
	Icon      string `json:"icon"`
	IsIncome  bool   `json:"isIncome"`
	IsSystem  bool   `json:"isSystem"`
	SortOrder int    `json:"sortOrder"`
}

// ─────────────────────────────────────────────────────────────────────────────

type BudgetPeriod string

const (
	BudgetMonthly BudgetPeriod = "monthly"
	BudgetWeekly  BudgetPeriod = "weekly"
	BudgetAnnual  BudgetPeriod = "annual"
)

type Budget struct {
	ID          int64        `json:"id"`
	CategoryID  int64        `json:"categoryId"`
	AmountCents int64        `json:"amountCents"`
	Period      BudgetPeriod `json:"period"`
	RollsOver   bool         `json:"rollsOver"`
	StartDate   time.Time    `json:"startDate"`
	EndDate     *time.Time   `json:"endDate"`
}

func (b *Budget) UnmarshalJSON(data []byte) error {
	type alias Budget
	aux := struct {
		StartDate flexTime  `json:"startDate"`
		EndDate   *flexTime `json:"endDate"`
		*alias
	}{
		alias: (*alias)(b),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	b.StartDate = time.Time(aux.StartDate)
	if aux.EndDate != nil {
		ed := time.Time(*aux.EndDate)
		if !ed.IsZero() {
			b.EndDate = &ed
		} else {
			b.EndDate = nil
		}
	} else {
		b.EndDate = nil
	}
	return nil
}

// ─────────────────────────────────────────────────────────────────────────────

type GoalType string

const (
	GoalSavings    GoalType = "savings"
	GoalDebtPayoff GoalType = "debt_payoff"
)

type Goal struct {
	ID              int64      `json:"id"`
	Name            string     `json:"name"`
	Type            GoalType   `json:"type"`
	TargetCents     int64      `json:"targetCents"`
	CurrentCents    int64      `json:"currentCents"`
	LinkedAccountID *int64     `json:"linkedAccountId"`
	TargetDate      *time.Time `json:"targetDate"`
	CreatedAt       time.Time  `json:"createdAt"`
	UpdatedAt       time.Time  `json:"updatedAt"`
}

// ─────────────────────────────────────────────────────────────────────────────

type PayeeRule struct {
	ID          int64  `json:"id"`
	Pattern     string `json:"pattern"`
	IsRegex     bool   `json:"isRegex"`
	ReplaceName string `json:"replaceName"`
	CategoryID  *int64 `json:"categoryId"`
	Priority    int    `json:"priority"`
}

// ─────────────────────────────────────────────────────────────────────────────

type AppSetting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}
