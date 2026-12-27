// Package schemaiso implements transaction-scoped PostgreSQL SET LOCAL ROLE isolation.
package schemaiso

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const defaultRollbackTimeout = 5 * time.Second

// Errors returned by NewRoleScopedPool.
var (
	ErrNilDB     = errors.New("schemaiso: db must not be nil")
	ErrEmptyRole = errors.New("schemaiso: role must not be empty")
)

// TxBeginner abstracts pgxpool.Pool / pgx.Conn transaction creation.
type TxBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// RoleScopedPool wraps a TxBeginner so every transaction executes SET LOCAL ROLE <role>.
type RoleScopedPool struct {
	db              TxBeginner
	role            string
	setRoleSQL      string
	rollbackTimeout time.Duration
}

var _ TxBeginner = (*RoleScopedPool)(nil)

// NewRoleScopedPool validates db and role and returns a RoleScopedPool.
func NewRoleScopedPool(db TxBeginner, role string) (*RoleScopedPool, error) {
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

// BeginTx starts a transaction and scopes it immediately with SET LOCAL ROLE.
//
//nolint:gocritic // hugeParam: matches pgx TxBeginner signature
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

// InTx executes fn inside a read-write transaction.
func InTx(ctx context.Context, db TxBeginner, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, db, pgx.TxOptions{}, func(tx pgx.Tx) error {
		return fn(ctx, tx)
	})
}

// InReadTx executes fn inside a read-only transaction.
func InReadTx(ctx context.Context, db TxBeginner, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return pgx.BeginTxFunc(ctx, db, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		return fn(ctx, tx)
	})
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
