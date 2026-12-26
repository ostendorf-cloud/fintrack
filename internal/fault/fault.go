// SPDX-License-Identifier: Elastic-2.0

// Package fault names what a person can do wrong, with the code the API answers.
package fault

import "time"

// Error is a refusal with a stable code. It never holds data of a person.
type Error struct {
	Status int
	Code   string
	// Detail is a fixed text for a person.
	Detail string
	// RetryAt is set when the same request can work from that time on.
	RetryAt *time.Time
}

func (e *Error) Error() string { return e.Code }

// Is matches errors of the same code.
func (e *Error) Is(target error) bool {
	other, ok := target.(*Error)
	return ok && other.Code == e.Code
}

// The refusals.
var (
	NotFound                  = &Error{Status: 404, Code: "not_found"}
	Invalid                   = &Error{Status: 400, Code: "invalid_request"}
	HouseholdExists           = &Error{Status: 409, Code: "household_exists", Detail: "A person is in at most one household."}
	AccountAlreadyInHousehold = &Error{Status: 409, Code: "account_already_in_household", Detail: "This bank account is already in the household."}
	AccountConnected          = &Error{Status: 409, Code: "account_connected", Detail: "Remove the bank connection first."}
	NotManager                = &Error{Status: 403, Code: "not_manager", Detail: "Only the person who manages the account may do this."}
	SharesExceed              = &Error{Status: 422, Code: "shares_exceed", Detail: "The shares add up to more than 100 percent."}
	SharesInvalid             = &Error{Status: 422, Code: "invalid_request", Detail: "Each share is for one member of the household, from 0 to 100 percent."}
	ApplicationExists         = &Error{Status: 409, Code: "application_exists"}
	ApplicationInUse          = &Error{Status: 409, Code: "application_in_use", Detail: "Remove its bank connections first."}
	ApplicationMissing        = &Error{Status: 409, Code: "application_missing", Detail: "Add your bank application first."}
	ApplicationRejected       = &Error{Status: 422, Code: "application_rejected", Detail: "The provider does not accept this application id and key."}
	ConnectionNotActive       = &Error{Status: 409, Code: "connection_not_active", Detail: "Give the consent again."}
	SyncLimitReached          = &Error{Status: 429, Code: "sync_limit_reached", Detail: "Banks allow few reads a day."}
	BankUnavailable           = &Error{Status: 502, Code: "bank_unavailable", Detail: "The bank provider does not answer."}
	BankRateLimited           = &Error{Status: 429, Code: "bank_rate_limited", Detail: "The bank allows no further request for now."}
	CategoryInUse             = &Error{Status: 409, Code: "category_in_use", Detail: "Name a category that takes over its transactions and rules."}
	CategoryFixed             = &Error{Status: 409, Code: "category_fixed", Detail: "Transfers and contributions have no subcategories and cannot be deleted."}
	LimitReached              = &Error{Status: 409, Code: "limit_reached", Detail: "A space holds at most 200 categories, 200 rules, 200 contracts, 100 budgets, 100 goals and 100 projects, a person 200 conversations with 50 questions each."}
	BudgetExists              = &Error{Status: 409, Code: "budget_exists", Detail: "This category has a budget for this period and currency."}
	GoalAccountUsed           = &Error{Status: 409, Code: "goal_account_used", Detail: "This account serves another goal."}
	ProjectClosed             = &Error{Status: 409, Code: "project_closed", Detail: "Reopen the project first."}
	AIUnavailable             = &Error{Status: 409, Code: "ai_unavailable", Detail: "The operator has set up no model."}
	AISwitchedOff             = &Error{Status: 409, Code: "ai_switched_off", Detail: "AI is switched off for your personal area."}
	QuestionRunning           = &Error{Status: 409, Code: "question_running", Detail: "Wait for the answer to the question before."}
	Unavailable               = &Error{Status: 503, Code: "unavailable", Detail: "The server is stopping."}
	UnknownBank               = &Error{Status: 404, Code: "not_found", Detail: "The provider has no bank of this name."}
	TooLarge                  = &Error{Status: 413, Code: "too_large", Detail: "The file is larger than 10 MiB."}
	AccountExists             = &Error{Status: 409, Code: "account_exists", Detail: "You have an account with this IBAN and currency."}
	TransactionNotManual      = &Error{Status: 409, Code: "transaction_not_manual", Detail: "Only a transaction entered by hand can be changed or deleted."}
	PreviewChanged            = &Error{Status: 409, Code: "preview_changed", Detail: "The account changed since the preview. Look at the preview again."}
	ImportUnreadable          = &Error{Status: 422, Code: "import_unreadable", Detail: "The file cannot be read as CAMT.053 or CSV."}
	ImportWrongAccount        = &Error{Status: 422, Code: "import_wrong_account", Detail: "The file belongs to another account or currency."}
	ImportTooManyRows         = &Error{Status: 422, Code: "import_too_many_rows", Detail: "A file has at most 10,000 rows."}
)

// SyncLimit is SyncLimitReached with the time from which a sync can start again.
func SyncLimit(retry time.Time) *Error {
	e := *SyncLimitReached
	e.RetryAt = &retry
	return &e
}
