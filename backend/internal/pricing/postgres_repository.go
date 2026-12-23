package pricing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
	"github.com/shopspring/decimal"
)

// PostgresRepository is a postgres implementation of Repository
type PostgresRepository struct {
	conn *sqlx.DB
}

// NewPostgresRepository returns a new instance of PostgresRepository
func NewPostgresRepository(dbClient *sqlx.DB) Repository {
	return &PostgresRepository{conn: dbClient}
}

// updateLastPriceDate sets the day of the last known close of an asset
const updateLastPriceDate = `UPDATE assets SET last_price_date = (SELECT MAX(price_date) FROM asset_prices WHERE asset_id = $1)
	WHERE id = $1`

// GetRange implements Repository
func (r *PostgresRepository) GetRange(ctx context.Context, assetID uuid.UUID, start, end time.Time) (map[string]decimal.Decimal, error) {
	var rows []struct {
		Date  time.Time       `db:"price_date"`
		Close decimal.Decimal `db:"close"`
	}
	err := r.conn.SelectContext(ctx, &rows, `SELECT price_date, close FROM asset_prices
		WHERE asset_id = $1 AND price_date BETWEEN $2 AND $3`,
		assetID, Day(start).Format(DateLayout), Day(end).Format(DateLayout))
	if err != nil {
		return nil, err
	}
	result := make(map[string]decimal.Decimal, len(rows))
	for _, row := range rows {
		result[row.Date.Format(DateLayout)] = row.Close
	}
	return result, nil
}

// LastBefore implements Repository
func (r *PostgresRepository) LastBefore(ctx context.Context, assetID uuid.UUID, day time.Time) (decimal.Decimal, bool, error) {
	var value decimal.Decimal
	err := r.conn.GetContext(ctx, &value, `SELECT close FROM asset_prices WHERE asset_id = $1 AND price_date < $2
		ORDER BY price_date DESC LIMIT 1`, assetID, Day(day).Format(DateLayout))
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, false, nil
	}
	if err != nil {
		return decimal.Zero, false, err
	}
	return value, true, nil
}

// Insert implements Repository
func (r *PostgresRepository) Insert(ctx context.Context, prices []Price) error {
	if len(prices) == 0 {
		return nil
	}
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	assets := map[uuid.UUID]bool{}
	for _, p := range prices {
		_, err = tx.ExecContext(ctx, `INSERT INTO asset_prices (asset_id, price_date, close, currency, source)
			VALUES ($1, $2, $3, $4, $5) ON CONFLICT (asset_id, price_date) DO NOTHING`,
			p.AssetID, p.Date.Format(DateLayout), p.Close.String(), p.Currency, p.Source)
		if err != nil {
			return err
		}
		assets[p.AssetID] = true
	}
	for assetID := range assets {
		if _, err = tx.ExecContext(ctx, updateLastPriceDate, assetID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Upsert implements Repository
func (r *PostgresRepository) Upsert(ctx context.Context, p Price) error {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO asset_prices (asset_id, price_date, close, currency, source)
		VALUES ($1, $2, $3, $4, $5) ON CONFLICT (asset_id, price_date)
		DO UPDATE SET close = EXCLUDED.close, currency = EXCLUDED.currency, source = EXCLUDED.source, created_at = NOW()`,
		p.AssetID, p.Date.Format(DateLayout), p.Close.String(), p.Currency, p.Source)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, updateLastPriceDate, p.AssetID); err != nil {
		return err
	}
	return tx.Commit()
}

// Delete implements Repository
func (r *PostgresRepository) Delete(ctx context.Context, assetID uuid.UUID, day time.Time) (bool, error) {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `DELETE FROM asset_prices WHERE asset_id = $1 AND price_date = $2`,
		assetID, Day(day).Format(DateLayout))
	if err != nil {
		return false, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if affected == 0 {
		return false, nil
	}
	if _, err = tx.ExecContext(ctx, updateLastPriceDate, assetID); err != nil {
		return false, err
	}
	return true, tx.Commit()
}

// Splits implements Repository
func (r *PostgresRepository) Splits(ctx context.Context, assetID uuid.UUID) (SplitState, error) {
	var row struct {
		Synced     bool       `db:"splits_synced"`
		FirstClose *time.Time `db:"first_close"`
	}
	if err := r.conn.GetContext(ctx, &row, `SELECT splits_synced,
			(SELECT MIN(price_date) FROM asset_prices WHERE asset_id = a.id) AS first_close
		FROM assets a WHERE id = $1`, assetID); err != nil {
		return SplitState{}, err
	}
	state := SplitState{Synced: row.Synced, FirstClose: row.FirstClose}
	err := r.conn.SelectContext(ctx, &state.Splits, `SELECT split_date, ratio FROM asset_splits
		WHERE asset_id = $1 ORDER BY split_date`, assetID)
	return state, err
}

// SaveSplits implements Repository
func (r *PostgresRepository) SaveSplits(ctx context.Context, assetID uuid.UUID, source models.PriceSource, splits []Split,
	closes map[string]decimal.Decimal) error {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, split := range splits {
		if _, err = tx.ExecContext(ctx, `INSERT INTO asset_splits (asset_id, split_date, ratio) VALUES ($1, $2, $3)
			ON CONFLICT (asset_id, split_date) DO UPDATE SET ratio = EXCLUDED.ratio WHERE asset_splits.ratio <> EXCLUDED.ratio`,
			assetID, split.Date.Format(DateLayout), split.Ratio.String()); err != nil {
			return err
		}
	}
	if len(closes) > 0 {
		days, values := make([]string, 0, len(closes)), make([]string, 0, len(closes))
		for day, value := range closes {
			days, values = append(days, day), append(values, value.String())
		}
		if _, err = tx.ExecContext(ctx, `UPDATE asset_prices p SET close = ROUND(v.close, 10), created_at = NOW()
			FROM UNNEST($3::date[], $4::numeric[]) AS v(price_date, close)
			WHERE p.asset_id = $1 AND p.source = $2 AND p.price_date = v.price_date AND p.close <> ROUND(v.close, 10)`,
			assetID, source, pq.Array(days), pq.Array(values)); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, `UPDATE assets SET splits_synced = TRUE WHERE id = $1`, assetID); err != nil {
		return err
	}
	return tx.Commit()
}
