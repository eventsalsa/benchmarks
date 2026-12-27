// Package schemaiso wraps pgxpool/TxBeginner instances so every transaction
// executes SET LOCAL ROLE <role>, ensuring PgBouncer-safe bounded-context
// PostgreSQL schema isolation.
package schemaiso

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
)

const defaultRollbackTimeout = 5 * time.Second

var (
	// ErrNilDB indicates NewRoleScopedPool received a nil TxBeginner.
	ErrNilDB = errors.New("schema isolation: db must not be nil")
	// ErrEmptyRole indicates NewRoleScopedPool received an empty role name.
	ErrEmptyRole = errors.New("schema isolation: role must not be empty")
)

// RoleScopedPool wraps a TxBeginner so every transaction begins with SET LOCAL ROLE <role>.
type RoleScopedPool struct {
	db              cqrspostgres.TxBeginner
	role            string
	setRoleSQL      string
	rollbackTimeout time.Duration
}

var _ cqrspostgres.TxBeginner = (*RoleScopedPool)(nil)

// NewRoleScopedPool validates db and role and returns a RoleScopedPool.
func NewRoleScopedPool(db cqrspostgres.TxBeginner, role string) (*RoleScopedPool, error) {
	if isNilValue(db) {
		return nil, ErrNilDB
	}
	trimmed := strings.TrimSpace(role)
	if trimmed == "" {
		return nil, ErrEmptyRole
	}
	return &RoleScopedPool{
		db:              db,
		role:            trimmed,
		setRoleSQL:      "SET LOCAL ROLE " + pgx.Identifier{trimmed}.Sanitize(),
		rollbackTimeout: defaultRollbackTimeout,
	}, nil
}

// BeginTx starts a transaction on the underlying pool and immediately scopes it with SET LOCAL ROLE.
// If SET LOCAL ROLE fails, the transaction is rolled back using a detached short timeout.
//
//nolint:gocritic // hugeParam: matches cqrspostgres.TxBeginner signature
func (p *RoleScopedPool) BeginTx(ctx context.Context, txOpts pgx.TxOptions) (pgx.Tx, error) {
	tx, err := p.db.BeginTx(ctx, txOpts)
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, p.setRoleSQL); err != nil {
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), p.rollbackTimeout)
		defer cancel()
		setErr := fmt.Errorf("set local role %q: %w", p.role, err)
		if rbErr := tx.Rollback(rbCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return nil, errors.Join(setErr, fmt.Errorf("rollback after set local role failure: %w", rbErr))
		}
		return nil, setErr
	}
	return tx, nil
}

func isNilValue(v any) bool {
	if v == nil {
		return true
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return rv.IsNil()
	default:
		return false
	}
}
