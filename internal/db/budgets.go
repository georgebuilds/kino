package db

import (
	"database/sql"
	"fmt"
	"time"

	"kino/internal/models"
)

// ── CRUD ──────────────────────────────────────────────────────────────────────

func (db *DB) ListBudgets() ([]models.Budget, error) {
	rows, err := db.Query(`
		SELECT id, category_id, amount_cents, period, rolls_over, start_date, end_date
		FROM budgets
		ORDER BY id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.Budget
	for rows.Next() {
		b, err := scanBudget(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (db *DB) CreateBudget(b *models.Budget) error {
	res, err := db.Exec(`
		INSERT INTO budgets(category_id, amount_cents, period, rolls_over, start_date, end_date)
		VALUES (?, ?, ?, ?, ?, ?)
	`, b.CategoryID, b.AmountCents, b.Period, b.RollsOver,
		b.StartDate.Format("2006-01-02"), nullTimeToStr(b.EndDate))
	if err != nil {
		return fmt.Errorf("create budget: %w", err)
	}
	b.ID, _ = res.LastInsertId()
	return nil
}

func (db *DB) UpdateBudget(b *models.Budget) error {
	res, err := db.Exec(`
		UPDATE budgets SET
			category_id  = ?,
			amount_cents = ?,
			period       = ?,
			rolls_over   = ?,
			start_date   = ?,
			end_date     = ?
		WHERE id = ?
	`, b.CategoryID, b.AmountCents, b.Period, b.RollsOver,
		b.StartDate.Format("2006-01-02"), nullTimeToStr(b.EndDate), b.ID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("budget not found")
	}
	return nil
}

func (db *DB) DeleteBudget(id int64) error {
	_, err := db.Exec(`DELETE FROM budgets WHERE id = ?`, id)
	return err
}

// ── Progress query ────────────────────────────────────────────────────────────

// BudgetWithSpend is the raw result of the progress query — both budget and
// actual spending for a given period. The App layer converts it to BudgetLine.
type BudgetWithSpend struct {
	Budget               models.Budget
	CategoryName         string
	CategoryColor        string
	CategoryIcon         string
	PeriodBudgetCents    int64 // base budget normalized to the requested window
	RolloverCents        int64 // unspent carry-over from prior periods when RollsOver is true
	EffectiveBudgetCents int64 // PeriodBudgetCents + RolloverCents
	SpentCents           int64
}

// UnbudgetedSpend is a category that has expense transactions this period but
// no matching budget row.
type UnbudgetedSpend struct {
	CategoryID    int64
	CategoryName  string
	CategoryColor string
	CategoryIcon  string
	SpentCents    int64
}

// PeriodTargetCents normalizes a budget's per-period target (in int64 cents)
// to the requested half-open calendar window [winStart, winEnd).
func PeriodTargetCents(amountCents int64, period models.BudgetPeriod, winStart, winEnd time.Time) int64 {
	if winStart.IsZero() || winEnd.IsZero() || !winEnd.After(winStart) {
		return amountCents
	}
	days := int64(winEnd.Sub(winStart) / (24 * time.Hour))
	if days <= 0 {
		return 0
	}

	switch period {
	case models.BudgetWeekly:
		return roundDiv(amountCents*days, 7)
	case models.BudgetAnnual:
		if months, ok := windowCalendarMonths(winStart, winEnd); ok {
			return roundDiv(amountCents*int64(months), 12)
		}
		daysInYear := int64(365)
		if isLeapYear(winStart.Year()) {
			daysInYear = 366
		}
		return roundDiv(amountCents*days, daysInYear)
	default: // models.BudgetMonthly
		if months, ok := windowCalendarMonths(winStart, winEnd); ok {
			return amountCents * int64(months)
		}
		monthEnd := winStart.AddDate(0, 1, 0)
		daysInMonth := int64(monthEnd.Sub(winStart) / (24 * time.Hour))
		if daysInMonth <= 0 {
			return amountCents
		}
		return roundDiv(amountCents*days, daysInMonth)
	}
}

func windowCalendarMonths(start, end time.Time) (int, bool) {
	months := (end.Year()-start.Year())*12 + int(end.Month()-start.Month())
	if months <= 0 {
		return 0, false
	}
	return months, start.AddDate(0, months, 0).Equal(end)
}

func isLeapYear(year int) bool {
	return (year%4 == 0 && year%100 != 0) || year%400 == 0
}

func roundDiv(num, den int64) int64 {
	if num >= 0 {
		return (num + den/2) / den
	}
	return -((-num + den/2) / den)
}

func (db *DB) computeRolloverCents(b models.Budget, winStart time.Time) (int64, error) {
	if !b.RollsOver || b.StartDate.IsZero() || winStart.IsZero() {
		return 0, nil
	}

	firstMonth := time.Date(b.StartDate.Year(), b.StartDate.Month(), 1, 0, 0, 0, 0, time.UTC)
	targetMonth := time.Date(winStart.Year(), winStart.Month(), 1, 0, 0, 0, 0, time.UTC)
	if !firstMonth.Before(targetMonth) {
		return 0, nil
	}

	rows, err := db.Query(`
		SELECT substr(date, 1, 7) AS ym, COALESCE(SUM(-amount_cents), 0)
		FROM transactions
		WHERE category_id = ?
		  AND date >= ?
		  AND date <  ?
		  AND amount_cents < 0
		  AND is_transfer = 0
		GROUP BY ym
	`, b.CategoryID, firstMonth.Format("2006-01-02"), targetMonth.Format("2006-01-02"))
	if err != nil {
		return 0, err
	}
	defer rows.Close()

	spentByMonth := make(map[string]int64)
	for rows.Next() {
		var ym string
		var spent int64
		if err := rows.Scan(&ym, &spent); err != nil {
			return 0, err
		}
		spentByMonth[ym] = spent
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	var carry int64
	for cur := firstMonth; cur.Before(targetMonth); cur = cur.AddDate(0, 1, 0) {
		next := cur.AddDate(0, 1, 0)
		target := PeriodTargetCents(b.AmountCents, b.Period, cur, next)
		spent := spentByMonth[cur.Format("2006-01")]
		remaining := target + carry - spent
		if remaining > 0 {
			carry = remaining
		} else {
			carry = 0
		}
	}
	return carry, nil
}

// GetBudgetProgress returns all budgets joined with their window's spending,
// period-normalized targets, and rollover carry-over, plus categories that
// have unbudgeted spending.
func (db *DB) GetBudgetProgress(dateFrom, dateTo string) ([]BudgetWithSpend, []UnbudgetedSpend, error) {
	// Budgeted rows with actual spend — only budgets whose date range overlaps
	// the requested month window (start_date < monthEnd AND (end_date IS NULL OR end_date >= monthStart)).
	rows, err := db.Query(`
		SELECT
			b.id, b.category_id, b.amount_cents, b.period, b.rolls_over,
			b.start_date, b.end_date,
			c.name, c.color, c.icon,
			COALESCE(SUM(CASE WHEN t.amount_cents < 0 THEN -t.amount_cents ELSE 0 END), 0) AS spent
		FROM budgets b
		JOIN categories c ON c.id = b.category_id
		LEFT JOIN transactions t
			ON  t.category_id = b.category_id
			AND t.date >= ?
			AND t.date <  ?
			AND t.amount_cents < 0
			AND t.is_transfer = 0
		WHERE b.start_date < ?
		  AND (b.end_date IS NULL OR b.end_date >= ?)
		GROUP BY b.id
		ORDER BY c.sort_order, c.name
	`, dateFrom, dateTo, dateTo, dateFrom)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	winStart := parseTime(dateFrom)
	winEnd := parseTime(dateTo)

	var budgeted []BudgetWithSpend
	for rows.Next() {
		var bws BudgetWithSpend
		var startDate, endDate sql.NullString

		err := rows.Scan(
			&bws.Budget.ID, &bws.Budget.CategoryID, &bws.Budget.AmountCents,
			&bws.Budget.Period, &bws.Budget.RollsOver,
			&startDate, &endDate,
			&bws.CategoryName, &bws.CategoryColor, &bws.CategoryIcon,
			&bws.SpentCents,
		)
		if err != nil {
			return nil, nil, err
		}
		if startDate.Valid {
			bws.Budget.StartDate = parseTime(startDate.String)
		}
		if endDate.Valid {
			t := parseTime(endDate.String)
			bws.Budget.EndDate = &t
		}
		bws.PeriodBudgetCents = PeriodTargetCents(bws.Budget.AmountCents, bws.Budget.Period, winStart, winEnd)
		bws.EffectiveBudgetCents = bws.PeriodBudgetCents
		budgeted = append(budgeted, bws)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	// Close rows before running follow-up rollover queries on the single SQLite connection.
	_ = rows.Close()

	for i := range budgeted {
		if !budgeted[i].Budget.RollsOver {
			continue
		}
		rollover, err := db.computeRolloverCents(budgeted[i].Budget, winStart)
		if err != nil {
			return nil, nil, err
		}
		budgeted[i].RolloverCents = rollover
		budgeted[i].EffectiveBudgetCents = budgeted[i].PeriodBudgetCents + rollover
	}

	// Unbudgeted spending — exclude only categories with an active budget in this window.
	urows, err := db.Query(`
		SELECT
			c.id, c.name, c.color, c.icon,
			COALESCE(SUM(-t.amount_cents), 0) AS spent
		FROM transactions t
		JOIN categories c ON c.id = t.category_id
		WHERE t.date >= ?
		  AND t.date <  ?
		  AND t.amount_cents < 0
		  AND t.is_transfer = 0
		  AND c.is_income   = 0
		  AND c.id NOT IN (
			SELECT category_id FROM budgets
			WHERE start_date < ? AND (end_date IS NULL OR end_date >= ?)
		  )
		GROUP BY c.id
		HAVING spent > 0
		ORDER BY spent DESC
	`, dateFrom, dateTo, dateTo, dateFrom)
	if err != nil {
		return nil, nil, err
	}
	defer urows.Close()

	var unbudgeted []UnbudgetedSpend
	for urows.Next() {
		var u UnbudgetedSpend
		if err := urows.Scan(&u.CategoryID, &u.CategoryName, &u.CategoryColor, &u.CategoryIcon, &u.SpentCents); err != nil {
			return nil, nil, err
		}
		unbudgeted = append(unbudgeted, u)
	}
	return budgeted, unbudgeted, urows.Err()
}

// ── Scan helpers ──────────────────────────────────────────────────────────────

func scanBudget(s scanner) (models.Budget, error) {
	var b models.Budget
	var startDate, endDate sql.NullString

	err := s.Scan(
		&b.ID, &b.CategoryID, &b.AmountCents, &b.Period, &b.RollsOver,
		&startDate, &endDate,
	)
	if err != nil {
		return b, err
	}
	if startDate.Valid {
		b.StartDate = parseTime(startDate.String)
	}
	if endDate.Valid {
		t := parseTime(endDate.String)
		b.EndDate = &t
	}
	return b, nil
}

// nullTimeToStr converts a nullable *time.Time to an interface{} suitable for
// SQLite TEXT or NULL insertion.
func nullTimeToStr(t *time.Time) interface{} {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}
