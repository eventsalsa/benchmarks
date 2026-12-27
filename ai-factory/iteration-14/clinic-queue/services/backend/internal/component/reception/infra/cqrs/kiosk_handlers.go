package cqrs

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"eventsalsa.dev/cqrs/command"
	"eventsalsa.dev/cqrs/persistence"
	"eventsalsa.dev/cqrs/query"

	"github.com/example/clinic-queue/services/backend/internal/component/reception/domain"
	recpersist "github.com/example/clinic-queue/services/backend/internal/component/reception/infra/persistence"
	recpublic "github.com/example/clinic-queue/services/backend/internal/component/reception/public"
	receptioncommandsv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/commands/v1"
	receptionqueriesv1 "github.com/example/clinic-queue/services/backend/internal/component/reception/public/queries/v1"
	"github.com/example/clinic-queue/services/backend/internal/shared/pagination"
)

// RegisterKioskCredentialHandlers registers issue/verify commands and metadata listing query.
func RegisterKioskCredentialHandlers(
	cmdBus *command.Bus,
	queryBus *query.Bus,
	kioskStore *recpersist.KioskCredentialStore,
	adapter persistence.Adapter[domain.KioskCredential, any],
	queries *recpersist.KioskCredentialQueries,
) error {
	if err := command.Register(cmdBus, command.Func[*receptioncommandsv1.IssueKioskCredential](func(ctx context.Context, cmd *receptioncommandsv1.IssueKioskCredential) error {
		if cmd == nil || strings.TrimSpace(cmd.GetSecret()) == "" {
			return domain.ErrInvalidKioskCredentialParameters
		}
		var expiresAt, issuedAt time.Time
		if ts := cmd.GetExpiresAt(); ts != nil && ts.IsValid() {
			expiresAt = ts.AsTime()
		}
		if ts := cmd.GetIssuedAt(); ts != nil && ts.IsValid() {
			issuedAt = ts.AsTime()
		}
		return kioskStore.Issue(ctx, domain.IssueKioskCredential{
			CredentialID: cmd.GetCredentialId(),
			KioskID:      cmd.GetKioskId(),
			Label:        cmd.GetLabel(),
			SecretHash:   kioskStore.HashSecret(cmd.GetSecret()),
			ExpiresAt:    expiresAt,
			IssuedAt:     issuedAt,
		})
	})); err != nil {
		return err
	}

	verifyHandler, err := persistence.NewCommandHandler(
		adapter,
		func(cmd *receptioncommandsv1.VerifyKioskCredential) string { return cmd.GetCredentialId() },
		func(s domain.KioskCredential, cmd *receptioncommandsv1.VerifyKioskCredential) ([]any, error) {
			if cmd == nil || strings.TrimSpace(cmd.GetSecret()) == "" {
				return nil, domain.ErrInvalidOrInactiveKioskCredential
			}
			var verifiedAt time.Time
			if ts := cmd.GetVerifiedAt(); ts != nil && ts.IsValid() {
				verifiedAt = ts.AsTime()
			}
			return domain.DecideVerifyKioskCredential(s, domain.VerifyKioskCredential{
				CredentialID:  cmd.GetCredentialId(),
				PresentedHash: kioskStore.HashSecret(cmd.GetSecret()),
				VerifiedAt:    verifiedAt,
			})
		},
	)
	if err != nil {
		return fmt.Errorf("verify kiosk credential handler: %w", err)
	}
	if err := command.Register(cmdBus, verifyHandler); err != nil {
		return err
	}

	return query.Register(queryBus, query.Func[*receptionqueriesv1.ListKioskCredentials, *receptionqueriesv1.KioskCredentialList](func(ctx context.Context, q *receptionqueriesv1.ListKioskCredentials) (*receptionqueriesv1.KioskCredentialList, error) {
		rows, total, qErr := queries.ListKioskCredentials(ctx, q.Status, int(q.GetLimit()), int(q.GetOffset()))
		if qErr != nil {
			if errors.Is(qErr, pagination.ErrInvalidPage) {
				return nil, recpublic.ErrInvalidInput
			}
			return nil, qErr
		}
		out := make([]*receptionqueriesv1.KioskCredentialView, 0, len(rows))
		for i := range rows {
			r := rows[i]
			item := &receptionqueriesv1.KioskCredentialView{
				CredentialId: r.CredentialID,
				KioskId:      r.KioskID,
				Label:        r.Label,
				Status:       r.Status,
				ExpiresAt:    timestamppb.New(r.ExpiresAt.UTC()),
				IssuedAt:     timestamppb.New(r.IssuedAt.UTC()),
			}
			if r.LastVerifiedAt != nil {
				item.LastVerifiedAt = timestamppb.New(r.LastVerifiedAt.UTC())
			}
			out = append(out, item)
		}
		return &receptionqueriesv1.KioskCredentialList{Items: out, Total: total}, nil
	}))
}
