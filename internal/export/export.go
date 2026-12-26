// SPDX-License-Identifier: Elastic-2.0

// Package export reads what a person takes with them: the accounts they manage, with all their
// transactions, their own shares and settings, the budgets, goals and projects
// they see and their questions. It reads no key and no session.
package export

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ostendorf-cloud/cashflut/internal/db"
	"github.com/ostendorf-cloud/cashflut/internal/db/sqlcgen"
	"github.com/ostendorf-cloud/cashflut/internal/goal"
	"github.com/ostendorf-cloud/cashflut/internal/importer"
	"github.com/ostendorf-cloud/cashflut/internal/project"
	"github.com/ostendorf-cloud/cashflut/internal/question"
)

// pageRows is how many transactions one query reads.
const pageRows = 2000

// Service reads exports.
type Service struct{ pool *pgxpool.Pool }

// New builds a Service.
func New(pool *pgxpool.Pool) *Service { return &Service{pool: pool} }

// Data is everything of a person besides who they are.
type Data struct {
	// Household is its name, empty without one.
	Household    string
	Applications []sqlcgen.ListBankApplicationsRow
	Connections  []sqlcgen.ListConnectionsRow
	Accounts     []Account
	// Shares are the own shares of household accounts, also of accounts of other members.
	Shares []sqlcgen.ListSharesOfSpacesRow
	// Budgets are the own ones and those of the household, which the person sees and changes.
	Budgets []Budget
	// Goals are the own ones and those of the household.
	Goals []Goal
	// Projects are the own ones and those of the household.
	Projects []Project
	// Conversations are the questions to the own data with their answers.
	Conversations []question.Conversation
}

// Budget is a budget with every limit, oldest first.
type Budget struct {
	sqlcgen.ExportBudgetsRow
	Limits []Limit
}

// Project is a project with the transactions it holds of the accounts that the person manages.
type Project struct {
	sqlcgen.ListProjectsRow
	TransactionIDs []uuid.UUID
}

// Goal is a savings goal as it is stored.
type Goal struct {
	sqlcgen.ListGoalsRow
	// AccountName is empty without a linked account that the goal may count.
	AccountName string
}

// Limit is a limit and the day from which it applies.
type Limit struct{ ValidFrom, Amount string }

// Account is a managed account with its rows.
type Account struct {
	sqlcgen.ListAccountsRow
	Balances     []sqlcgen.ExportBalancesRow
	Transactions []sqlcgen.ExportTransactionsRow
	Imports      []sqlcgen.ExportImportsRow
	Mapping      *importer.Mapping
	Contracts    []sqlcgen.ExportContractsRow
	Rejections   []sqlcgen.ExportContractRejectionsRow
}

func managed(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]sqlcgen.ListAccountsRow, error) {
	rows, err := q.ListAccounts(ctx, sqlcgen.ListAccountsParams{UserID: userID})
	if err != nil {
		return nil, fmt.Errorf("list the accounts: %w", err)
	}
	out := rows[:0]
	for _, row := range rows {
		if row.ManagedBy == userID {
			out = append(out, row)
		}
	}
	return out, nil
}

// transactions reads every transaction of the managed accounts, oldest first.
func transactions(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID, each func(sqlcgen.ExportTransactionsRow) error) error {
	params := sqlcgen.ExportTransactionsParams{ManagedBy: userID, MaxRows: pageRows}
	for {
		rows, err := q.ExportTransactions(ctx, params)
		if err != nil {
			return fmt.Errorf("list the transactions: %w", err)
		}
		for _, row := range rows {
			if err := each(row); err != nil {
				return err
			}
		}
		if len(rows) < pageRows {
			return nil
		}
		last := rows[len(rows)-1]
		params.AfterDate, params.AfterID = &last.BookingDate, &last.ID
	}
}

// cell keeps a spreadsheet from reading a text as a formula.
func cell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r\n", rune(text[0])) {
		return "'" + text
	}
	return text
}

// file starts a CSV file with a byte order mark, so that a spreadsheet reads it as UTF-8.
func file(header ...string) (*bytes.Buffer, *csv.Writer, error) {
	buf := bytes.NewBufferString("\ufeff")
	w := csv.NewWriter(buf)
	return buf, w, w.Write(header)
}

func flush(buf *bytes.Buffer, w *csv.Writer) ([]byte, error) {
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	return buf.Bytes(), nil
}

// Accounts is the CSV file of the managed accounts.
func (s *Service) Accounts(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	buf, w, err := file("name", "kind", "currency", "iban", "space", "balance", "balance_date")
	if err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		rows, err := managed(ctx, q, userID)
		if err != nil {
			return err
		}
		for _, a := range rows {
			iban := ""
			if a.Iban != nil {
				iban = *a.Iban
			}
			if err := w.Write([]string{cell(a.Name), a.Kind, a.Currency, cell(iban), cell(a.SpaceName), a.Balance, a.BalanceAsOf}); err != nil {
				return fmt.Errorf("write the file: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return flush(buf, w)
}

// Transactions is the CSV file of the transactions of the managed accounts.
func (s *Service) Transactions(ctx context.Context, userID uuid.UUID) ([]byte, error) {
	buf, w, err := file("account", "booking_date", "value_date", "amount", "currency", "counterparty", "iban", "purpose",
		"bank_code", "merchant_category_code", "source",
		"category_key", "category_name", "category_source")
	if err != nil {
		return nil, fmt.Errorf("write the file: %w", err)
	}
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		return transactions(ctx, q, userID, func(t sqlcgen.ExportTransactionsRow) error {
			return w.Write([]string{
				cell(t.AccountName), t.BookingDate, t.ValueDate, t.Amount, t.Currency, cell(t.CounterpartyName),
				cell(t.CounterpartyIban), cell(t.Purpose), cell(t.BankCode), cell(t.MerchantCategoryCode), t.Source,
				t.CategoryKey, cell(t.CategoryName), t.CategorySource,
			})
		})
	})
	if err != nil {
		return nil, err
	}
	return flush(buf, w)
}

// Data is everything of a person.
func (s *Service) Data(ctx context.Context, userID uuid.UUID) (out Data, err error) {
	err = db.InUserTx(ctx, s.pool, userID, func(q *sqlcgen.Queries) error {
		household, err := q.GetSpaceOfUser(ctx, sqlcgen.GetSpaceOfUserParams{UserID: userID, Kind: "household"})
		switch {
		case err == nil:
			out.Household = household.Name
		case !db.IsNoRows(err):
			return fmt.Errorf("find the household: %w", err)
		}
		if out.Applications, err = q.ListBankApplications(ctx, userID); err != nil {
			return fmt.Errorf("list the applications: %w", err)
		}
		if out.Connections, err = q.ListConnections(ctx, sqlcgen.ListConnectionsParams{UserID: userID}); err != nil {
			return fmt.Errorf("list the connections: %w", err)
		}
		shares, err := q.ListSharesOfSpaces(ctx, userID)
		if err != nil {
			return fmt.Errorf("list the shares: %w", err)
		}
		for _, share := range shares {
			if share.UserID == userID {
				out.Shares = append(out.Shares, share)
			}
		}
		if out.Budgets, err = budgets(ctx, q, userID); err != nil {
			return err
		}
		if out.Goals, err = goals(ctx, q, userID); err != nil {
			return err
		}
		if out.Projects, err = projects(ctx, q, userID); err != nil {
			return err
		}
		if out.Conversations, err = question.All(ctx, q, userID, time.Now()); err != nil {
			return err
		}
		out.Accounts, err = accounts(ctx, q, userID)
		return err
	})
	return out, err
}

// projects reads the stored projects. What they cost is a computed figure and not part of them.
func projects(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Project, error) {
	rows, err := q.ListProjects(ctx, sqlcgen.ListProjectsParams{UserID: userID, MaxRows: project.MaxRows})
	if err != nil {
		return nil, fmt.Errorf("list the projects: %w", err)
	}
	links, err := q.ExportProjectTransactions(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the transactions of the projects: %w", err)
	}
	held := map[uuid.UUID][]uuid.UUID{}
	for _, l := range links {
		held[l.ProjectID] = append(held[l.ProjectID], l.TransactionID)
	}
	out := make([]Project, len(rows))
	for i, row := range rows {
		out[i] = Project{ListProjectsRow: row, TransactionIDs: held[row.ID]}
	}
	return out, nil
}

// goals reads the stored goals. What is saved of them is a computed figure and not part of it.
func goals(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Goal, error) {
	rows, err := q.ListGoals(ctx, sqlcgen.ListGoalsParams{UserID: userID, MaxRows: goal.MaxRows})
	if err != nil {
		return nil, fmt.Errorf("list the goals: %w", err)
	}
	accounts, err := goal.Accounts(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Goal, len(rows))
	for i, row := range rows {
		out[i].ListGoalsRow = row
		if row.AccountID == nil {
			continue
		}
		if a, ok := accounts[*row.AccountID]; ok && goal.Counts(row, a) {
			out[i].AccountName = a.Name
		}
	}
	return out, nil
}

// budgets puts the rows of one budget together, which follow each other.
func budgets(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Budget, error) {
	rows, err := q.ExportBudgets(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the budgets: %w", err)
	}
	var out []Budget
	for _, row := range rows {
		if len(out) == 0 || out[len(out)-1].ID != row.ID {
			out = append(out, Budget{ExportBudgetsRow: row})
		}
		last := &out[len(out)-1]
		last.Limits = append(last.Limits, Limit{ValidFrom: row.ValidFrom, Amount: row.Amount})
	}
	return out, nil
}

func accounts(ctx context.Context, q *sqlcgen.Queries, userID uuid.UUID) ([]Account, error) {
	rows, err := managed(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Account, len(rows))
	byID := map[uuid.UUID]*Account{}
	for i, row := range rows {
		out[i].ListAccountsRow = row
		byID[row.ID] = &out[i]
	}
	balances, err := q.ExportBalances(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the balances: %w", err)
	}
	for _, b := range balances {
		if a := byID[b.AccountID]; a != nil {
			a.Balances = append(a.Balances, b)
		}
	}
	imports, err := q.ExportImports(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the imports: %w", err)
	}
	for _, x := range imports {
		if a := byID[x.AccountID]; a != nil {
			a.Imports = append(a.Imports, x)
		}
	}
	mappings, err := q.ExportCsvMappings(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the mappings: %w", err)
	}
	for _, m := range mappings {
		if a := byID[m.AccountID]; a != nil {
			a.Mapping = &importer.Mapping{}
			if err := json.Unmarshal(m.Mapping, a.Mapping); err != nil {
				return nil, fmt.Errorf("read a mapping: %w", err)
			}
		}
	}
	contracts, err := q.ExportContracts(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the contracts: %w", err)
	}
	for _, c := range contracts {
		if a := byID[c.AccountID]; a != nil {
			a.Contracts = append(a.Contracts, c)
		}
	}
	rejections, err := q.ExportContractRejections(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list the rejections: %w", err)
	}
	for _, r := range rejections {
		if a := byID[r.AccountID]; a != nil {
			a.Rejections = append(a.Rejections, r)
		}
	}
	err = transactions(ctx, q, userID, func(t sqlcgen.ExportTransactionsRow) error {
		if a := byID[t.AccountID]; a != nil {
			a.Transactions = append(a.Transactions, t)
		}
		return nil
	})
	return out, err
}
