package repositories

import (
	"context"
	"database/sql"
	"sync"

	"github.com/Zapharaos/fihub-backend/internal/models"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
)

// PropertiesRepository stores the properties and the loans. Every method is restricted to the rows of the user.
type PropertiesRepository interface {
	// ListProperties returns the properties of a user, with their valuations sorted by day
	ListProperties(ctx context.Context, userID uuid.UUID) ([]models.Property, error)
	// ListLoans returns the loans of a user, with their changes sorted by day
	ListLoans(ctx context.Context, userID uuid.UUID) ([]models.Loan, error)
	// SaveProperty creates a property (nil id) or replaces it with its valuations (ErrPropertyNotFound when unknown)
	SaveProperty(ctx context.Context, userID uuid.UUID, p models.Property) (uuid.UUID, error)
	// DeleteProperty deletes a property and its valuations; its loans are kept (ErrPropertyNotFound when unknown)
	DeleteProperty(ctx context.Context, userID, id uuid.UUID) error
	// SaveLoan creates a loan (nil id) or replaces it with its changes (ErrLoanNotFound when unknown, ErrPropertyNotFound when its
	// property is not one of the user)
	SaveLoan(ctx context.Context, userID uuid.UUID, l models.Loan) (uuid.UUID, error)
	// DeleteLoan deletes a loan (ErrLoanNotFound when unknown)
	DeleteLoan(ctx context.Context, userID, id uuid.UUID) error
}

// PropertiesPostgres is the postgres implementation of PropertiesRepository
type PropertiesPostgres struct {
	conn *sqlx.DB
}

// NewPropertiesPostgres returns a new postgres properties repository
func NewPropertiesPostgres(conn *sqlx.DB) PropertiesRepository {
	return &PropertiesPostgres{conn: conn}
}

// ListProperties implements PropertiesRepository
func (r *PropertiesPostgres) ListProperties(ctx context.Context, userID uuid.UUID) ([]models.Property, error) {
	properties := []models.Property{}
	if err := r.conn.SelectContext(ctx, &properties, `SELECT id, name, currency, purchased_on::text AS purchased_on, purchase_price, fees,
			share, sold_on::text AS sold_on
		FROM properties WHERE user_id = $1 ORDER BY purchased_on, created_at, id`, userID); err != nil {
		return nil, err
	}
	var valuations []struct {
		PropertyID uuid.UUID `db:"property_id"`
		models.PropertyValuation
	}
	if err := r.conn.SelectContext(ctx, &valuations, `SELECT v.property_id, v.valued_on::text AS valued_on, v.value
		FROM property_valuations v JOIN properties p ON p.id = v.property_id WHERE p.user_id = $1 ORDER BY v.valued_on`, userID); err != nil {
		return nil, err
	}
	index := map[uuid.UUID]int{}
	for i := range properties {
		index[properties[i].ID] = i
	}
	for _, v := range valuations {
		if i, ok := index[v.PropertyID]; ok {
			properties[i].Valuations = append(properties[i].Valuations, v.PropertyValuation)
		}
	}
	return properties, nil
}

// ListLoans implements PropertiesRepository
func (r *PropertiesPostgres) ListLoans(ctx context.Context, userID uuid.UUID) ([]models.Loan, error) {
	loans := []models.Loan{}
	err := r.conn.SelectContext(ctx, &loans, `SELECT id, property_id, name, currency, amount, rate, started_on::text AS started_on, months,
			payment, insurance, share, closed_on::text AS closed_on
		FROM loans WHERE user_id = $1 ORDER BY started_on, created_at, id`, userID)
	if err != nil {
		return nil, err
	}
	var changes []struct {
		LoanID uuid.UUID `db:"loan_id"`
		models.LoanChange
	}
	if err := r.conn.SelectContext(ctx, &changes, `SELECT c.loan_id, c.changed_on::text AS changed_on, c.repaid, c.rate, c.payment, c.keep_payment
		FROM loan_changes c JOIN loans l ON l.id = c.loan_id WHERE l.user_id = $1 ORDER BY c.changed_on`, userID); err != nil {
		return nil, err
	}
	index := map[uuid.UUID]int{}
	for i := range loans {
		index[loans[i].ID] = i
	}
	for _, c := range changes {
		if i, ok := index[c.LoanID]; ok {
			loans[i].Changes = append(loans[i].Changes, c.LoanChange)
		}
	}
	return loans, nil
}

// SaveProperty implements PropertiesRepository
func (r *PropertiesPostgres) SaveProperty(ctx context.Context, userID uuid.UUID, p models.Property) (uuid.UUID, error) {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if p.ID == uuid.Nil {
		p.ID = uuid.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO properties (id, user_id, name, currency, purchased_on, purchase_price, fees, share, sold_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
			p.ID, userID, p.Name, p.Currency, p.PurchasedOn, p.PurchasePrice, p.Fees, p.Share, p.SoldOn)
	} else {
		err = found(models.ErrPropertyNotFound)(tx.ExecContext(ctx, `UPDATE properties SET name = $3, currency = $4, purchased_on = $5,
			purchase_price = $6, fees = $7, share = $8, sold_on = $9 WHERE id = $1 AND user_id = $2`,
			p.ID, userID, p.Name, p.Currency, p.PurchasedOn, p.PurchasePrice, p.Fees, p.Share, p.SoldOn))
	}
	if err != nil {
		return uuid.Nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM property_valuations WHERE property_id = $1`, p.ID); err != nil {
		return uuid.Nil, err
	}
	for _, v := range p.Valuations {
		if _, err = tx.ExecContext(ctx, `INSERT INTO property_valuations (property_id, valued_on, value) VALUES ($1, $2, $3)`,
			p.ID, v.Date, v.Value); err != nil {
			return uuid.Nil, err
		}
	}
	return p.ID, tx.Commit()
}

// DeleteProperty implements PropertiesRepository
func (r *PropertiesPostgres) DeleteProperty(ctx context.Context, userID, id uuid.UUID) error {
	return found(models.ErrPropertyNotFound)(r.conn.ExecContext(ctx, `DELETE FROM properties WHERE id = $1 AND user_id = $2`, id, userID))
}

// SaveLoan implements PropertiesRepository
func (r *PropertiesPostgres) SaveLoan(ctx context.Context, userID uuid.UUID, l models.Loan) (uuid.UUID, error) {
	tx, err := r.conn.BeginTxx(ctx, nil)
	if err != nil {
		return uuid.Nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if l.PropertyID != nil {
		var owned bool
		if err := tx.GetContext(ctx, &owned, `SELECT EXISTS (SELECT 1 FROM properties WHERE id = $1 AND user_id = $2)`, *l.PropertyID, userID); err != nil {
			return uuid.Nil, err
		}
		if !owned {
			return uuid.Nil, models.ErrPropertyNotFound
		}
	}
	if l.ID == uuid.Nil {
		l.ID = uuid.New()
		_, err = tx.ExecContext(ctx, `INSERT INTO loans (id, user_id, property_id, name, currency, amount, rate, started_on, months, payment,
				insurance, share, closed_on)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			l.ID, userID, l.PropertyID, l.Name, l.Currency, l.Amount, l.Rate, l.StartedOn, l.Months, l.Payment, l.Insurance, l.Share, l.ClosedOn)
	} else {
		err = found(models.ErrLoanNotFound)(tx.ExecContext(ctx, `UPDATE loans SET property_id = $3, name = $4, currency = $5, amount = $6, rate = $7,
				started_on = $8, months = $9, payment = $10, insurance = $11, share = $12, closed_on = $13
			WHERE id = $1 AND user_id = $2`,
			l.ID, userID, l.PropertyID, l.Name, l.Currency, l.Amount, l.Rate, l.StartedOn, l.Months, l.Payment, l.Insurance, l.Share, l.ClosedOn))
	}
	if err != nil {
		return uuid.Nil, err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM loan_changes WHERE loan_id = $1`, l.ID); err != nil {
		return uuid.Nil, err
	}
	for _, c := range l.Changes {
		if _, err = tx.ExecContext(ctx, `INSERT INTO loan_changes (loan_id, changed_on, repaid, rate, payment, keep_payment)
			VALUES ($1, $2, $3, $4, $5, $6)`, l.ID, c.Date, c.Repaid, c.Rate, c.Payment, c.KeepPayment); err != nil {
			return uuid.Nil, err
		}
	}
	return l.ID, tx.Commit()
}

// DeleteLoan implements PropertiesRepository
func (r *PropertiesPostgres) DeleteLoan(ctx context.Context, userID, id uuid.UUID) error {
	return found(models.ErrLoanNotFound)(r.conn.ExecContext(ctx, `DELETE FROM loans WHERE id = $1 AND user_id = $2`, id, userID))
}

// found returns missing when a write changed no row
func found(missing error) func(sql.Result, error) error {
	return func(result sql.Result, err error) error {
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n > 0 {
			return err
		}
		return missing
	}
}

var (
	_propertiesMu sync.RWMutex
	_properties   PropertiesRepository
)

// PropertiesR is used to access the global properties repository singleton
func PropertiesR() PropertiesRepository {
	_propertiesMu.RLock()
	defer _propertiesMu.RUnlock()
	return _properties
}

// ReplacePropertiesGlobals affects a new repository to the global properties repository singleton
func ReplacePropertiesGlobals(r PropertiesRepository) func() {
	_propertiesMu.Lock()
	defer _propertiesMu.Unlock()
	prev := _properties
	_properties = r
	return func() { ReplacePropertiesGlobals(prev) }
}
