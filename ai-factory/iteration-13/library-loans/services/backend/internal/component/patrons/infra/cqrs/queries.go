package cqrs

import (
	"context"
	"errors"
	"fmt"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/query"

	"github.com/example/library-loans/services/backend/internal/component/patrons/domain"
	"github.com/example/library-loans/services/backend/internal/component/patrons/infra/persistence"
	"github.com/example/library-loans/services/backend/internal/component/patrons/public"
	pubqueries "github.com/example/library-loans/services/backend/internal/component/patrons/public/queries/v1"
	"github.com/example/library-loans/services/backend/internal/shared/infra/queryutil"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

// RegisterQueries registers all patrons read-side query handlers onto bus.
func RegisterQueries(bus *query.Bus, db schemaiso.TxBeginner, crypto persistence.CryptoDeps) error {
	if err := query.Register(bus, query.Func[*pubqueries.GetPatron, *pubqueries.PatronView](
		func(ctx context.Context, q *pubqueries.GetPatron) (*pubqueries.PatronView, error) {
			var view *pubqueries.PatronView
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				var v pubqueries.PatronView
				var emailEnc, phoneEnc, addrEnc *string
				var regAt, updAt time.Time
				err := tx.QueryRow(txCtx, `
					SELECT patron_id, membership_number, full_name, status,
					       email_enc, phone_enc, address_enc, suspension_reason,
					       registered_at, updated_at
					FROM patrons.patron_summaries
					WHERE patron_id = $1
				`, q.GetPatronId()).Scan(
					&v.PatronId, &v.MembershipNumber, &v.FullName, &v.Status,
					&emailEnc, &phoneEnc, &addrEnc, &v.SuspensionReason,
					&regAt, &updAt,
				)
				if errors.Is(err, pgx.ErrNoRows) {
					return public.ErrNotFound
				}
				if err != nil {
					return err
				}
				if v.Status != domain.StatusErased {
					sessions := persistence.NewSessionCache(crypto.Envelope)
					defer sessions.Close()
					email, phone, addr, decErr := persistence.DecryptContact(txCtx, tx, crypto, sessions, v.PatronId, emailEnc, phoneEnc, addrEnc)
					if decErr != nil {
						return decErr
					}
					v.Email, v.Phone, v.Address = email, phone, addr
				}
				v.RegisteredAt = timestamppb.New(regAt)
				v.UpdatedAt = timestamppb.New(updAt)
				view = &v
				return nil
			})
			return view, err
		},
	)); err != nil {
		return err
	}

	return query.Register(bus, query.Func[*pubqueries.ListPatrons, *pubqueries.ListPatronsResult](
		func(ctx context.Context, q *pubqueries.ListPatrons) (*pubqueries.ListPatronsResult, error) {
			limit, offset := queryutil.NormalizePagination(q.GetLimit(), q.GetOffset())
			psql := sq.StatementBuilder.PlaceholderFormat(sq.Dollar)

			where := sq.And{}
			if s := q.GetStatus(); s != "" {
				where = append(where, sq.Eq{"status": s})
			}
			if e := q.GetEmail(); e != "" {
				norm := domain.NormalizeEmail(e)
				bidx := persistence.HashEmail(crypto.EmailHash, norm)
				if bidx == nil {
					return &pubqueries.ListPatronsResult{}, nil
				}
				where = append(where, sq.Eq{"email_bidx": *bidx})
			}

			res := &pubqueries.ListPatronsResult{}
			err := schemaiso.InReadTx(ctx, db, func(txCtx context.Context, tx pgx.Tx) error {
				countSQL, countArgs, err := psql.Select("COUNT(*)").
					From("patrons.patron_summaries").
					Where(where).
					ToSql()
				if err != nil {
					return fmt.Errorf("build count query: %w", err)
				}
				if err := tx.QueryRow(txCtx, countSQL, countArgs...).Scan(&res.Total); err != nil {
					return err
				}

				listSQL, listArgs, err := psql.
					Select("patron_id", "membership_number", "full_name", "status",
						"email_enc", "phone_enc", "address_enc", "suspension_reason",
						"registered_at", "updated_at").
					From("patrons.patron_summaries").
					Where(where).
					OrderBy("registered_at DESC", "patron_id ASC").
					Limit(limit).
					Offset(offset).
					ToSql()
				if err != nil {
					return fmt.Errorf("build list query: %w", err)
				}
				rows, err := tx.Query(txCtx, listSQL, listArgs...)
				if err != nil {
					return err
				}
				defer rows.Close()

				type rawRow struct {
					view       *pubqueries.PatronView
					emailEnc   *string
					phoneEnc   *string
					addressEnc *string
					regAt      time.Time
					updAt      time.Time
				}
				var rawRows []rawRow
				for rows.Next() {
					rr := rawRow{view: &pubqueries.PatronView{}}
					if err := rows.Scan(
						&rr.view.PatronId, &rr.view.MembershipNumber, &rr.view.FullName, &rr.view.Status,
						&rr.emailEnc, &rr.phoneEnc, &rr.addressEnc, &rr.view.SuspensionReason,
						&rr.regAt, &rr.updAt,
					); err != nil {
						return err
					}
					rawRows = append(rawRows, rr)
				}
				if err := rows.Err(); err != nil {
					return err
				}
				rows.Close()

				sessions := persistence.NewSessionCache(crypto.Envelope)
				defer sessions.Close()
				for i := range rawRows {
					rr := &rawRows[i]
					if rr.view.Status != domain.StatusErased {
						email, phone, addr, decErr := persistence.DecryptContact(
							txCtx, tx, crypto, sessions, rr.view.PatronId, rr.emailEnc, rr.phoneEnc, rr.addressEnc,
						)
						if decErr != nil {
							return decErr
						}
						rr.view.Email, rr.view.Phone, rr.view.Address = email, phone, addr
					}
					rr.view.RegisteredAt = timestamppb.New(rr.regAt)
					rr.view.UpdatedAt = timestamppb.New(rr.updAt)
					res.Items = append(res.Items, rr.view)
				}
				return nil
			})
			return res, err
		},
	))
}
