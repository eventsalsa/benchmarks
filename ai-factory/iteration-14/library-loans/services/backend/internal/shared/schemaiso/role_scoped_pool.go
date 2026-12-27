package schemaiso

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"time"

	"github.com/jackc/pgx/v5"
)

const defaultRollbackTimeout = 5 * time.Second

var (
	// ErrNilDB indicates NewRoleScopedPool received a nil TxBeginner.
	ErrNilDB = errors.New("schema isolation: db must not be nil")
	// ErrEmptyRole indicates NewRoleScopedPool received an empty role name.
	ErrEmptyRole = errors.New("schema isolation: role must not be empty")
)

// TxBeginner abstracts pgx transaction creation without pulling event-store packages.
type TxBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

// RoleScopedPool wraps a TxBeginner so every transaction begins with SET LOCAL ROLE <role>.
// SET LOCAL ROLE resets automatically on commit/rollback, safe for transaction pooling.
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
	if role == "" {
		return nil, ErrEmptyRole
	}
	return &RoleScopedPool{
		db:              db,
		role:            role,
		setRoleSQL:      "SET LOCAL ROLE " + pgx.Identifier{role}.Sanitize(),
		rollbackTimeout: defaultRollbackTimeout,
	}, nil
}

// BeginTx starts a transaction and immediately scopes it via SET LOCAL ROLE.
func (p *RoleScopedPool) BeginTx(ctx context.Context, txOpts pgx.TxOptions) (pgx.Tx, error) { //nolint:gocritic // hugeParam: matches pgx.TxOptions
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

// InTx executes fn inside a read-write transaction scoped by b.
func InTx(ctx context.Context, b TxBeginner, fn func(context.Context, pgx.Tx) error) error {
	return inTxWithOpts(ctx, b, pgx.TxOptions{}, fn)
}

// InReadTx executes fn inside a read-only transaction scoped by b.
func InReadTx(ctx context.Context, b TxBeginner, fn func(context.Context, pgx.Tx) error) error {
	return inTxWithOpts(ctx, b, pgx.TxOptions{AccessMode: pgx.ReadOnly}, fn)
}

func inTxWithOpts(ctx context.Context, b TxBeginner, opts pgx.TxOptions, fn func(context.Context, pgx.Tx) error) error { //nolint:gocritic // hugeParam: matches pgx.TxOptions
	tx, err := b.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer func() {
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), defaultRollbackTimeout)
		defer cancel()
		_ = tx.Rollback(rbCtx)
	}()
	if err := fn(ctx, tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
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
