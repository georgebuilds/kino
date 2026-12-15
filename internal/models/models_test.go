package models

import (
	"encoding/json"
	"testing"
)

func TestTransactionUnmarshalJSON_AcceptsDateOnlyAndRFC3339(t *testing.T) {
	cases := []struct {
		name     string
		payload  string
		wantDate string
	}{
		{
			name:     "date-only string",
			payload:  `{"accountId":1,"date":"2026-03-15","amountCents":-4250,"payee":"Whole Foods"}`,
			wantDate: "2026-03-15",
		},
		{
			name:     "rfc3339 utc string",
			payload:  `{"accountId":1,"date":"2026-03-15T00:00:00Z","amountCents":-4250,"payee":"Whole Foods"}`,
			wantDate: "2026-03-15",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var tx Transaction
			if err := json.Unmarshal([]byte(tc.payload), &tx); err != nil {
				t.Fatalf("json.Unmarshal(%s): %v", tc.name, err)
			}
			if got := tx.Date.Format("2006-01-02"); got != tc.wantDate {
				t.Errorf("Date = %q, want %q", got, tc.wantDate)
			}
			if tx.AmountCents != -4250 || tx.Payee != "Whole Foods" {
				t.Errorf("unexpected fields: %+v", tx)
			}
		})
	}
}

func TestBudgetUnmarshalJSON_AcceptsDateOnlyAndRFC3339(t *testing.T) {
	cases := []struct {
		name      string
		payload   string
		wantStart string
		wantEnd   string
	}{
		{
			name:      "date-only start and end",
			payload:   `{"categoryId":3,"amountCents":50000,"period":"monthly","rollsOver":true,"startDate":"2026-04-01","endDate":"2026-12-31"}`,
			wantStart: "2026-04-01",
			wantEnd:   "2026-12-31",
		},
		{
			name:      "rfc3339 start with null end",
			payload:   `{"categoryId":3,"amountCents":50000,"period":"monthly","rollsOver":false,"startDate":"2026-04-01T00:00:00Z","endDate":null}`,
			wantStart: "2026-04-01",
			wantEnd:   "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var b Budget
			if err := json.Unmarshal([]byte(tc.payload), &b); err != nil {
				t.Fatalf("json.Unmarshal(%s): %v", tc.name, err)
			}
			if got := b.StartDate.Format("2006-01-02"); got != tc.wantStart {
				t.Errorf("StartDate = %q, want %q", got, tc.wantStart)
			}
			if tc.wantEnd == "" {
				if b.EndDate != nil {
					t.Errorf("EndDate = %v, want nil", b.EndDate)
				}
			} else {
				if b.EndDate == nil || b.EndDate.Format("2006-01-02") != tc.wantEnd {
					t.Errorf("EndDate = %v, want %q", b.EndDate, tc.wantEnd)
				}
			}
		})
	}
}
