package finance

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/nyarunda/erp-platform/internal/access"
)

// postingRules explains the rules that the posting service names. The words in brackets come with
// the refusal.
var postingRules = map[string]string{
	"posting_two_lines":           "Enter at least two lines.",
	"posting_balance":             "Debits and credits are not equal.",
	"posting_no_period":           "No fiscal year has this date. Choose another date, or add the year on the Periods page.",
	"posting_date_future":         "This date is after today, and your company does not allow that.",
	"posting_period_future":       "The period of this date is not open yet.",
	"posting_period_closed":       "The period of this date is closed.",
	"posting_period_adjusting":    "The period of this date takes only adjustments.",
	"posting_account_unknown":     "Line {line}: choose an account.",
	"posting_account_group":       "Line {line}: {account} is a group. Choose an account inside it.",
	"posting_account_off":         "Line {line}: {account} is switched off.",
	"posting_account_control":     "Line {line}: {account} is a control account. Its own module posts to it.",
	"posting_account_detail":      "Line {line}: {account} is kept for each {subject}. Choose the type {type} on this line, and then the account.",
	"posting_sub_account_unknown": "Line {line}: choose an account of this type.",
	"posting_sub_account_off":     "Line {line}: {subject} is switched off.",
	"posting_amount_zero":         "Line {line}: enter an amount.",
	"posting_amount_large":        "Line {line}: this amount is too large.",
	"posting_amount_decimals":     "Line {line}: an amount can have up to four decimals.",
	"posting_currency_missing":    "Line {line}: {account} is kept in {subject}, so enter the amount in {subject} too.",
	"posting_currency_differs":    "Line {line}: the amounts in the two currencies do not fit together.",
	"posting_journal_limit":       "This journal is larger than your company allows for one journal.",
	"posting_value_unknown":       "Line {line}: this dimension value does not exist.",
	"posting_value_group":         "Line {line}: {subject} is a group. Choose a value of {dimension} inside it.",
	"posting_value_off":           "Line {line}: {subject} is switched off. Choose another value of {dimension}.",
	"posting_value_company":       "Line {line}: this company does not use the dimension {dimension}.",
	"posting_value_twice":         "Line {line}: choose only one value of {dimension}.",
	"posting_value_required":      "Line {line}: {account} needs a value for {dimension}.",
	"posting_value_blocked":       "Line {line}: {account} takes no value for {dimension}.",
	"posting_value_within":        "Line {line}: for {account}, choose a value of {dimension} inside {subject}.",
	"posting_combination":         "{subject} cannot be used together on one line.",
	"posting_clearing_account":    "The clearing account {account} cannot be used. It must be switched on, be in the company's currency and not be a control account. Change it in Finance setup.",
	"posting_tax":                 "Line {line}: the setup of this tax has just changed, so nothing was posted. Please try again.",
	"posting_key_used":            "This journal was already posted with other content. Open Journals to see it.",
	"posting_reversed_already":    "This journal is already reversed.",
	"posting_reversal_itself":     "This journal is itself a reversal. Post a new journal instead.",
	"posting_reversal_early":      "A reversal cannot be dated before its journal.",
}

const (
	lockNotAvailable = "55P03"
	queryCanceled    = "57014"
	deadlockDetected = "40P01"
)

// explainPosting turns a refusal of the posting service into words for the user.
func explainPosting(err error) error {
	broken, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	if slices.Contains([]string{lockNotAvailable, queryCanceled, deadlockDetected}, broken.Code) {
		return access.Refuse(access.Invalid, "The system is busy, so nothing was posted. Please try again.")
	}
	words := postingRules[broken.ConstraintName]
	if words == "" {
		return err
	}
	var detail map[string]string
	if err := json.Unmarshal([]byte(broken.Detail), &detail); err != nil {
		return err
	}
	if broken.ConstraintName == "posting_account_detail" {
		kind, _ := findSubType(detail["subject"])
		detail["type"], detail["subject"] = kind.Name, strings.ToLower(kind.Name)
	}
	var pairs []string
	for name, text := range detail {
		pairs = append(pairs, "{"+name+"}", text)
	}
	return access.Refuse(access.Invalid, "%s", strings.NewReplacer(pairs...).Replace(words))
}
