package repositories

import (
	"context"
	"sync"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

// GoalsRepository stores the goals. Every method is restricted to the rows of the user.
type GoalsRepository interface {
	// ListGoals returns the goals of a user, with their accounts, sorted by target date (the ones without last)
	ListGoals(ctx context.Context, userID uuid.UUID) ([]models.Goal, error)
	// SaveGoal creates a goal (nil id) or replaces it with its accounts (ErrGoalNotFound when unknown, ErrGoalAccountsInvalid
	// when an account is not one of the user)
	SaveGoal(ctx context.Context, userID uuid.UUID, g models.Goal) (uuid.UUID, error)
	// DeleteGoal deletes a goal (ErrGoalNotFound when unknown)
	DeleteGoal(ctx context.Context, userID, id uuid.UUID) error
}

// GoalsPostgres is the postgres implementation of GoalsRepository
type GoalsPostgres struct {
	conn *sqlx.DB
}

// NewGoalsPostgres returns a new postgres goals repository
func NewGoalsPostgres(conn *sqlx.DB) GoalsRepository {
	return &GoalsPostgres{conn: conn}
}

// ListGoals implements GoalsRepository
func (r *GoalsPostgres) ListGoals(ctx context.Context, userID uuid.UUID) ([]models.Goal, error) {
	goals := []models.Goal{}
	if err := r.conn.SelectContext(ctx, &goals, `SELECT id, name, kind, currency, target, start_date::text AS start_date,
			target_date::text AS target_date, share, all_accounts
		FROM goals WHERE user_id = $1 ORDER BY goals.target_date, created_at, id`, userID); err != nil {
		return nil, err
	}
	var accounts []struct {
		GoalID    uuid.UUID `db:"goal_id"`
		AccountID uuid.UUID `db:"account_id"`
	}
	if err := r.conn.SelectContext(ctx, &accounts, `SELECT a.goal_id, a.account_id
		FROM goal_accounts a JOIN goals g ON g.id = a.goal_id WHERE g.user_id = $1 ORDER BY a.account_id`, userID); err != nil {
		return nil, err
	}
	index := map[uuid.UUID]int{}
	for i := range goals {
		index[goals[i].ID] = i
	}
	for _, a := range accounts {
		if i, ok := index[a.GoalID]; ok {
			goals[i].AccountIDs = append(goals[i].AccountIDs, a.AccountID)
		}
	}
	return goals, nil
}

// SaveGoal implements GoalsRepository
func (r *GoalsPostgres) SaveGoal(ctx context.Context, userID uuid.UUID, g models.Goal) (uuid.UUID, error) {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if g.ID == uuid.Nil {
		g.ID = uuid.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO goals (id, user_id, name, kind, currency, target, start_date, target_date, share, all_accounts)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`,
			g.ID, userID, g.Name, g.Kind, g.Currency, g.Target, g.StartDate, g.TargetDate, g.Share, g.AllAccounts)
	} else {
		err = found(models.ErrGoalNotFound)(tx.ExecContext(ctx, `UPDATE goals SET name = $3, kind = $4, currency = $5, target = $6,
			start_date = $7, target_date = $8, share = $9, all_accounts = $10 WHERE id = $1 AND user_id = $2`,
			g.ID, userID, g.Name, g.Kind, g.Currency, g.Target, g.StartDate, g.TargetDate, g.Share, g.AllAccounts))
	}
	if err != nil {
		return uuid.Nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM goal_accounts WHERE goal_id = $1`, g.ID); err != nil {
		return uuid.Nil, err
	}
	ids := make([]string, len(g.AccountIDs))
	for i, id := range g.AccountIDs {
		ids[i] = id.String()
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO goal_accounts (goal_id, account_id)
		SELECT $1, id FROM accounts WHERE user_id = $2 AND id = ANY($3::uuid[])`, g.ID, userID, pq.Array(ids))
	if err != nil {
		return uuid.Nil, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return uuid.Nil, err
	} else if n != int64(len(ids)) {
		return uuid.Nil, models.ErrGoalAccountsInvalid
	}
	return g.ID, tx.Commit()
}

// DeleteGoal implements GoalsRepository
func (r *GoalsPostgres) DeleteGoal(ctx context.Context, userID, id uuid.UUID) error {
	return found(models.ErrGoalNotFound)(r.conn.ExecContext(ctx, `DELETE FROM goals WHERE id = $1 AND user_id = $2`, id, userID))
}

var (
	_goalsMu sync.RWMutex
	_goals   GoalsRepository
)

// GoalsR is used to access the global goals repository singleton
func GoalsR() GoalsRepository {
	_goalsMu.RLock()
	defer _goalsMu.RUnlock()
	return _goals
}

// ReplaceGoalsGlobals affects a new repository to the global goals repository singleton
func ReplaceGoalsGlobals(r GoalsRepository) func() {
	_goalsMu.Lock()
	defer _goalsMu.Unlock()
	prev := _goals
	_goals = r
	return func() { ReplaceGoalsGlobals(prev) }
}
