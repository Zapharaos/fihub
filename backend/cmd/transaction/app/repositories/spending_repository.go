package repositories

import (
	"fmt"
	"sync"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

// SpendingRepository is a storage interface for the spending categories. Every method is scoped by the user id.
type SpendingRepository interface {
	// Rows returns the transactions of the bank accounts in [from, to), chronologically, with the category chosen by
	// the user, and the number of bank accounts of the user
	Rows(userID uuid.UUID, from, to time.Time) ([]models.TransactionStatsRow, int64, error)
	// FirstYear returns the year of the first transaction of the bank accounts (0: none)
	FirstYear(userID uuid.UUID) (int32, error)
	// Checks returns the months checked by the user in [from, to)
	Checks(userID uuid.UUID, from, to time.Time) ([]models.SpendingCheck, error)
	// SaveChecks marks months as checked, again when they already were
	SaveChecks(userID uuid.UUID, checks []models.SpendingCheck) error
	DeleteChecks(userID uuid.UUID, from, to time.Time) error
	// SetPaymentCategory stores the choice of the user (uuid.Nil: back to the automatic category)
	SetPaymentCategory(userID, transactionID, categoryID uuid.UUID) error
	// PaymentCategories returns the categories chosen by hand, by transaction
	PaymentCategories(userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error)
	ListCategories(userID uuid.UUID) ([]models.SpendingCategory, error)
	// CreateCategory creates a category of the spending, or of the income
	CreateCategory(userID uuid.UUID, name, icon string, income bool) (models.SpendingCategory, error)
	// UpdateCategory changes the name (empty: back to the one of a default category) and the icon (empty: default)
	UpdateCategory(userID, categoryID uuid.UUID, name, icon string) (models.SpendingCategory, error)
	DeleteCategory(userID, categoryID uuid.UUID) error
	// SetBudgets replaces the budgets of a spending category: each one applies from its month until the next one (invalid: none)
	SetBudgets(userID, categoryID uuid.UUID, budgets map[time.Time]decimal.NullDecimal) (models.SpendingCategory, error)
	// BudgetUsers returns the users with a budget and the budget alert turned on (only: this user)
	BudgetUsers(only uuid.NullUUID) ([]models.BudgetUser, error)
	// MarkBudgetAlert records an alert and tells whether it is the first one for this budget, threshold and month
	MarkBudgetAlert(userID, categoryID uuid.UUID, budget string, threshold int64, month time.Time) (bool, error)
	// RecurringChoices returns what the user said about some payees
	RecurringChoices(userID uuid.UUID) (map[string]string, error)
	// SetRecurringChoice stores what the user says about a payee (empty: back to the detection)
	SetRecurringChoice(userID uuid.UUID, payee, choice string) error
	ListRules(userID uuid.UUID) ([]models.SpendingRule, error)
	CreateRule(userID uuid.UUID, pattern string, categoryID uuid.UUID) (models.SpendingRule, error)
	UpdateRule(userID, ruleID uuid.UUID, pattern string, categoryID uuid.UUID) (models.SpendingRule, error)
	DeleteRule(userID, ruleID uuid.UUID) error
	// InvestmentBrokers returns the names of the brokers of the user, without those where they also have a bank
	// account: a payment to such a bank is not always an investment
	InvestmentBrokers(userID uuid.UUID) ([]string, error)
}

var (
	_globalSpendingRepositoryMu sync.RWMutex
	_globalSpendingRepository   SpendingRepository
)

// Spending is used to access the global spending repository singleton
func Spending() SpendingRepository {
	_globalSpendingRepositoryMu.RLock()
	defer _globalSpendingRepositoryMu.RUnlock()
	return _globalSpendingRepository
}

// ReplaceSpendingGlobals affect a new repository to the global spending repository singleton
func ReplaceSpendingGlobals(repository SpendingRepository) func() {
	_globalSpendingRepositoryMu.Lock()
	defer _globalSpendingRepositoryMu.Unlock()
	prev := _globalSpendingRepository
	_globalSpendingRepository = repository
	return func() { ReplaceSpendingGlobals(prev) }
}

// PostgresSpendingRepository is a postgres interface for SpendingRepository
type PostgresSpendingRepository struct {
	conn *sqlx.DB
}

// NewPostgresSpendingRepository returns a new instance of PostgresSpendingRepository
func NewPostgresSpendingRepository(dbClient *sqlx.DB) SpendingRepository {
	return &PostgresSpendingRepository{conn: dbClient}
}

const spendingCategoryColumns = `id, COALESCE(key, '') AS key, COALESCE(name, '') AS name, COALESCE(icon, '') AS icon, income,
	COALESCE((SELECT trim_scale(b.amount)::text FROM spending_budgets b WHERE b.category_id = spending_categories.id
		AND b.month <= (now() AT TIME ZONE 'UTC')::date ORDER BY b.month DESC LIMIT 1), '') AS budget`

// Rows implements SpendingRepository
func (r *PostgresSpendingRepository) Rows(userID uuid.UUID, from, to time.Time) ([]models.TransactionStatsRow, int64, error) {
	var accounts int64
	if err := r.conn.Get(&accounts, `SELECT COUNT(*) FROM accounts WHERE user_id = $1 AND type = 'bank'`, userID); err != nil {
		return nil, 0, err
	}
	rows := []models.TransactionStatsRow{}
	err := r.conn.Select(&rows, `SELECT t.id, t.date, t.transaction_type, t.price, t.fee, t.currency, t.fee_currency,
       ac.id AS account_id, ac.name AS account_name, COALESCE(t.counterparty_name, '') AS counterparty,
       COALESCE(NULLIF(t.remittance_info, ''), t.notes, '') AS description,
       COALESCE(t.merchant_category_code, '') AS merchant_category_code, tc.category_id
FROM transactions AS t
JOIN accounts AS ac ON t.account_id = ac.id
LEFT JOIN transaction_categories AS tc ON tc.transaction_id = t.id
WHERE t.user_id = $1 AND ac.type = 'bank' AND t.date >= $2 AND t.date < $3
ORDER BY t.date ASC, t.created_at ASC, t.id ASC`, userID, from.UTC(), to.UTC())
	return rows, accounts, err
}

// FirstYear implements SpendingRepository
func (r *PostgresSpendingRepository) FirstYear(userID uuid.UUID) (int32, error) {
	var year int32
	err := r.conn.Get(&year, `SELECT COALESCE(EXTRACT(YEAR FROM MIN(t.date) AT TIME ZONE 'UTC'), 0)::int FROM transactions t
		JOIN accounts ac ON ac.id = t.account_id WHERE t.user_id = $1 AND ac.type = 'bank'`, userID)
	return year, err
}

// Checks implements SpendingRepository
func (r *PostgresSpendingRepository) Checks(userID uuid.UUID, from, to time.Time) ([]models.SpendingCheck, error) {
	checks := []models.SpendingCheck{}
	err := r.conn.Select(&checks, `SELECT to_char(month, 'YYYY-MM') AS month, checked_at, fingerprint FROM spending_checks
		WHERE user_id = $1 AND month >= $2 AND month < $3 ORDER BY spending_checks.month`, userID, from.Format(time.DateOnly), to.Format(time.DateOnly))
	return checks, err
}

// SaveChecks implements SpendingRepository
func (r *PostgresSpendingRepository) SaveChecks(userID uuid.UUID, checks []models.SpendingCheck) error {
	months, fingerprints := make([]string, len(checks)), make([]string, len(checks))
	for i, check := range checks {
		months[i], fingerprints[i] = check.Month+"-01", check.Fingerprint
	}
	_, err := r.conn.Exec(`INSERT INTO spending_checks (user_id, month, fingerprint)
		SELECT $1, * FROM unnest($2::date[], $3::text[])
		ON CONFLICT (user_id, month) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, checked_at = EXCLUDED.checked_at`,
		userID, pq.Array(months), pq.Array(fingerprints))
	return err
}

// DeleteChecks implements SpendingRepository
func (r *PostgresSpendingRepository) DeleteChecks(userID uuid.UUID, from, to time.Time) error {
	_, err := r.conn.Exec(`DELETE FROM spending_checks WHERE user_id = $1 AND month >= $2 AND month < $3`,
		userID, from.Format(time.DateOnly), to.Format(time.DateOnly))
	return err
}

// SetPaymentCategory implements SpendingRepository
func (r *PostgresSpendingRepository) SetPaymentCategory(userID, transactionID, categoryID uuid.UUID) error {
	if categoryID == uuid.Nil {
		_, err := r.conn.Exec(`DELETE FROM transaction_categories tc USING transactions t
			WHERE t.id = tc.transaction_id AND t.id = $1 AND t.user_id = $2`, transactionID, userID)
		return err
	}
	result, err := r.conn.Exec(`INSERT INTO transaction_categories (transaction_id, category_id)
		SELECT t.id, c.id FROM transactions t
		JOIN accounts ac ON ac.id = t.account_id AND ac.type = 'bank'
		JOIN spending_categories c ON c.user_id = t.user_id
		WHERE t.id = $1 AND t.user_id = $2 AND c.id = $3
		ON CONFLICT (transaction_id) DO UPDATE SET category_id = EXCLUDED.category_id`, transactionID, userID, categoryID)
	return affectedOr(result, err, models.ErrSpendingCategoryNotFound)
}

// PaymentCategories implements SpendingRepository
func (r *PostgresSpendingRepository) PaymentCategories(userID uuid.UUID) (map[uuid.UUID]uuid.UUID, error) {
	var rows []struct {
		TransactionID uuid.UUID `db:"transaction_id"`
		CategoryID    uuid.UUID `db:"category_id"`
	}
	err := r.conn.Select(&rows, `SELECT tc.transaction_id, tc.category_id FROM transaction_categories tc
		JOIN transactions t ON t.id = tc.transaction_id WHERE t.user_id = $1`, userID)
	categories := make(map[uuid.UUID]uuid.UUID, len(rows))
	for _, row := range rows {
		categories[row.TransactionID] = row.CategoryID
	}
	return categories, err
}

// ListCategories implements SpendingRepository
func (r *PostgresSpendingRepository) ListCategories(userID uuid.UUID) ([]models.SpendingCategory, error) {
	categories := []models.SpendingCategory{}
	err := r.conn.Select(&categories, `SELECT `+spendingCategoryColumns+` FROM spending_categories
		WHERE user_id = $1 ORDER BY created_at, key, id`, userID)
	if err != nil {
		return nil, err
	}
	var budgets []struct {
		CategoryID uuid.UUID `db:"category_id"`
		models.SpendingBudget
	}
	if err = r.conn.Select(&budgets, `SELECT b.category_id, to_char(b.month, 'YYYY-MM') AS month, COALESCE(trim_scale(b.amount)::text, '') AS amount
		FROM spending_budgets b JOIN spending_categories c ON c.id = b.category_id WHERE c.user_id = $1 ORDER BY b.month`, userID); err != nil {
		return nil, err
	}
	history := map[uuid.UUID][]models.SpendingBudget{}
	for _, b := range budgets {
		history[b.CategoryID] = append(history[b.CategoryID], b.SpendingBudget)
	}
	for i := range categories {
		categories[i].Budgets = history[categories[i].ID]
	}
	return categories, nil
}

// CreateCategory implements SpendingRepository
func (r *PostgresSpendingRepository) CreateCategory(userID uuid.UUID, name, icon string, income bool) (models.SpendingCategory, error) {
	var category models.SpendingCategory
	err := r.conn.Get(&category, `INSERT INTO spending_categories (user_id, name, icon, income)
		SELECT $1, $2, NULLIF($4, ''), $5 WHERE (SELECT COUNT(*) FROM spending_categories WHERE user_id = $1) < $3
		RETURNING `+spendingCategoryColumns, userID, name, models.SpendingMaxCategories, icon, income)
	return category, mapSpendingError(err, models.ErrSpendingLimitExceeded, models.ErrSpendingCategoryExists)
}

// UpdateCategory implements SpendingRepository
func (r *PostgresSpendingRepository) UpdateCategory(userID, categoryID uuid.UUID, name, icon string) (models.SpendingCategory, error) {
	var category models.SpendingCategory
	err := r.conn.Get(&category, `UPDATE spending_categories SET name = NULLIF($3, ''), icon = NULLIF($4, '')
		WHERE id = $1 AND user_id = $2
		RETURNING `+spendingCategoryColumns, categoryID, userID, name, icon)
	if isPgError(err, pgCheckViolation) { // no name left: not a default category
		return category, models.ErrSpendingNameInvalid
	}
	return category, mapSpendingError(err, models.ErrSpendingCategoryNotFound, models.ErrSpendingCategoryExists)
}

// DeleteCategory implements SpendingRepository (its rules and the choices made with it go with it). The investments stay:
// without their key, which a new category does not have, the transfers to the brokers would count as spending.
func (r *PostgresSpendingRepository) DeleteCategory(userID, categoryID uuid.UUID) error {
	var investments bool
	if err := r.conn.Get(&investments, `SELECT EXISTS (SELECT 1 FROM spending_categories WHERE id = $1 AND user_id = $2 AND key = $3)`,
		categoryID, userID, models.SpendingInvestmentsKey); err != nil {
		return err
	}
	if investments {
		return models.ErrSpendingCategoryInvalid
	}
	result, err := r.conn.Exec(`DELETE FROM spending_categories WHERE id = $1 AND user_id = $2`, categoryID, userID)
	return affectedOr(result, err, models.ErrSpendingCategoryNotFound)
}

// SetBudgets implements SpendingRepository
func (r *PostgresSpendingRepository) SetBudgets(userID, categoryID uuid.UUID, budgets map[time.Time]decimal.NullDecimal) (models.SpendingCategory, error) {
	var category models.SpendingCategory
	tx, err := r.conn.Beginx()
	if err != nil {
		return category, err
	}
	defer func() { _ = tx.Rollback() }()

	// locked: two changes at the same time do not mix their budgets
	var id uuid.UUID
	if err = tx.Get(&id, `SELECT id FROM spending_categories WHERE id = $1 AND user_id = $2 AND NOT income FOR UPDATE`, categoryID, userID); err != nil {
		return category, mapSpendingError(err, models.ErrSpendingCategoryNotFound, nil)
	}
	if _, err = tx.Exec(`DELETE FROM spending_budgets WHERE category_id = $1`, categoryID); err != nil {
		return category, err
	}
	for month, amount := range budgets {
		if _, err = tx.Exec(`INSERT INTO spending_budgets (category_id, month, amount) VALUES ($1, $2, $3)`,
			categoryID, month.Format(time.DateOnly), amount); err != nil {
			return category, err
		}
	}
	// a budget equal to the one before changes nothing
	if _, err = tx.Exec(`DELETE FROM spending_budgets b
		USING (SELECT month, LAG(amount) OVER (ORDER BY month) AS previous FROM spending_budgets WHERE category_id = $1) h
		WHERE b.category_id = $1 AND b.month = h.month AND b.amount IS NOT DISTINCT FROM h.previous`, categoryID); err != nil {
		return category, err
	}
	if err = tx.Get(&category, `SELECT `+spendingCategoryColumns+` FROM spending_categories WHERE id = $1`, categoryID); err != nil {
		return category, err
	}
	return category, tx.Commit()
}

// BudgetUsers implements SpendingRepository
func (r *PostgresSpendingRepository) BudgetUsers(only uuid.NullUUID) ([]models.BudgetUser, error) {
	users := []models.BudgetUser{}
	err := r.conn.Select(&users, `SELECT u.id, u.analysis_currency FROM users u
		WHERE u.alert_budget AND u.blocked_at IS NULL AND ($1::uuid IS NULL OR u.id = $1)
			AND EXISTS (SELECT 1 FROM spending_categories c JOIN spending_budgets b ON b.category_id = c.id WHERE c.user_id = u.id AND b.amount IS NOT NULL)`, only)
	return users, err
}

// MarkBudgetAlert implements SpendingRepository. The budget is part of the target: a changed budget starts again.
func (r *PostgresSpendingRepository) MarkBudgetAlert(userID, categoryID uuid.UUID, budget string, threshold int64, month time.Time) (bool, error) {
	result, err := r.conn.Exec(`INSERT INTO alerts_sent (user_id, kind, target, alert_date)
		VALUES ($1, 'budget', $2, $3) ON CONFLICT DO NOTHING`,
		userID, fmt.Sprintf("%s:%s:%d", categoryID, budget, threshold), month.Format(time.DateOnly))
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// ListRules implements SpendingRepository
func (r *PostgresSpendingRepository) ListRules(userID uuid.UUID) ([]models.SpendingRule, error) {
	rules := []models.SpendingRule{}
	err := r.conn.Select(&rules, `SELECT id, pattern, category_id FROM spending_rules WHERE user_id = $1
		ORDER BY lower(pattern)`, userID)
	return rules, err
}

// CreateRule implements SpendingRepository
func (r *PostgresSpendingRepository) CreateRule(userID uuid.UUID, pattern string, categoryID uuid.UUID) (models.SpendingRule, error) {
	var count int
	if err := r.conn.Get(&count, `SELECT COUNT(*) FROM spending_rules WHERE user_id = $1`, userID); err != nil {
		return models.SpendingRule{}, err
	}
	if count >= models.SpendingMaxRules {
		return models.SpendingRule{}, models.ErrSpendingLimitExceeded
	}
	var rule models.SpendingRule
	err := r.conn.Get(&rule, `INSERT INTO spending_rules (user_id, pattern, category_id)
		SELECT user_id, $3, id FROM spending_categories WHERE id = $1 AND user_id = $2
		RETURNING id, pattern, category_id`, categoryID, userID, pattern)
	return rule, mapSpendingError(err, models.ErrSpendingCategoryNotFound, models.ErrSpendingRuleExists)
}

// UpdateRule implements SpendingRepository
func (r *PostgresSpendingRepository) UpdateRule(userID, ruleID uuid.UUID, pattern string, categoryID uuid.UUID) (models.SpendingRule, error) {
	var rule models.SpendingRule
	err := r.conn.Get(&rule, `UPDATE spending_rules r SET pattern = $3, category_id = c.id
		FROM spending_categories c
		WHERE r.id = $1 AND r.user_id = $2 AND c.id = $4 AND c.user_id = $2
		RETURNING r.id, r.pattern, r.category_id`, ruleID, userID, pattern, categoryID)
	return rule, mapSpendingError(err, models.ErrSpendingRuleNotFound, models.ErrSpendingRuleExists)
}

// DeleteRule implements SpendingRepository
func (r *PostgresSpendingRepository) DeleteRule(userID, ruleID uuid.UUID) error {
	result, err := r.conn.Exec(`DELETE FROM spending_rules WHERE id = $1 AND user_id = $2`, ruleID, userID)
	return affectedOr(result, err, models.ErrSpendingRuleNotFound)
}

// RecurringChoices implements SpendingRepository
func (r *PostgresSpendingRepository) RecurringChoices(userID uuid.UUID) (map[string]string, error) {
	var rows []struct {
		Payee  string `db:"payee"`
		Choice string `db:"choice"`
	}
	err := r.conn.Select(&rows, `SELECT payee, choice FROM spending_recurring WHERE user_id = $1`, userID)
	choices := make(map[string]string, len(rows))
	for _, row := range rows {
		choices[row.Payee] = row.Choice
	}
	return choices, err
}

// SetRecurringChoice implements SpendingRepository
func (r *PostgresSpendingRepository) SetRecurringChoice(userID uuid.UUID, payee, choice string) error {
	if choice == "" {
		_, err := r.conn.Exec(`DELETE FROM spending_recurring WHERE user_id = $1 AND payee = $2`, userID, payee)
		return err
	}
	result, err := r.conn.Exec(`INSERT INTO spending_recurring (user_id, payee, choice)
		SELECT $1, $2::varchar, $3 WHERE (SELECT COUNT(*) FROM spending_recurring WHERE user_id = $1 AND payee <> $2) < $4
		ON CONFLICT (user_id, payee) DO UPDATE SET choice = EXCLUDED.choice`, userID, payee, choice, models.SpendingMaxRecurring)
	return affectedOr(result, err, models.ErrSpendingLimitExceeded)
}

// InvestmentBrokers implements SpendingRepository
func (r *PostgresSpendingRepository) InvestmentBrokers(userID uuid.UUID) ([]string, error) {
	names := []string{}
	err := r.conn.Select(&names, `SELECT b.name FROM accounts ac JOIN brokers b ON b.id = ac.broker_id
		WHERE ac.user_id = $1 GROUP BY b.id, b.name HAVING bool_and(ac.type <> 'bank') ORDER BY b.name`, userID)
	return names, err
}
