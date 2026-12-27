package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"time"
	"uuid"

	wmnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/jackc/pgx/v5"

	cqrspostgres "eventsalsa.dev/cqrs/persistence/postgres"
	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	ledgerpersist "github.com/example/treasury-ledger/services/backend/internal/component/ledger/infra/persistence"
	transferspersist "github.com/example/treasury-ledger/services/backend/internal/component/transfers/infra/persistence"
	"github.com/example/treasury-ledger/services/backend/internal/config"
	"github.com/example/treasury-ledger/services/backend/internal/shared/broker"
	"github.com/example/treasury-ledger/services/backend/internal/shared/schemaiso"
)

var errUsage = errors.New("usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> -context <transfers|ledger> [flags]")

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dlq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errUsage
	}

	subcmd := args[0]
	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	bcFlag := fs.String("context", "", "Bounded context (transfers|ledger)")
	queue := fs.String("queue", "", "Queue name filter")
	idFlag := fs.String("id", "", "Entry UUID")
	actor := fs.String("actor", "", "Operator actor identifier")
	note := fs.String("note", "", "Audit note")
	subject := fs.String("subject", "", "Subject ID for GDPR scrub")
	olderThan := fs.Duration("older-than", 90*24*time.Hour, "Archive purge age threshold")
	limit := fs.Int("limit", 50, "List or purge batch limit")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	var (
		role string
		q    *dlqpostgres.DLQ
		err  error
	)
	switch *bcFlag {
	case "transfers":
		role = "transfers_rw"
		q, err = transferspersist.NewDLQ()
	case "ledger":
		role = "ledger_rw"
		q, err = ledgerpersist.NewDLQ()
	default:
		return fmt.Errorf("-context must be transfers or ledger (%w)", errUsage)
	}
	if err != nil {
		return err
	}

	cfg, err := config.LoadDLQ()
	if err != nil {
		return err
	}
	logger := bootstrap.NewLogger(cfg.LogLevel)

	ctx := context.Background()
	rawPool, err := bootstrap.NewPool(ctx, cfg.AppRWDatabaseURL.Expose(), 4, 10*time.Second)
	if err != nil {
		return err
	}
	defer rawPool.Close()

	scopedPool, err := schemaiso.NewRoleScopedPool(rawPool, role)
	if err != nil {
		return err
	}

	switch subcmd {
	case "stats":
		var stats dlq.Stats
		if err := cqrspostgres.InReadTx(ctx, scopedPool, func(txCtx context.Context, tx pgx.Tx) error {
			var qErr error
			stats, qErr = q.Stats(txCtx, tx)
			return qErr
		}); err != nil {
			return err
		}
		fmt.Printf("pending=%d redriving=%d queues=%d\n", stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
		return nil

	case "list":
		var entries []dlq.Entry
		if err := cqrspostgres.InReadTx(ctx, scopedPool, func(txCtx context.Context, tx pgx.Tx) error {
			var qErr error
			entries, qErr = q.List(txCtx, tx, dlq.ListFilter{Queue: *queue, Limit: *limit})
			return qErr
		}); err != nil {
			return err
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
		return nil

	case "redrive":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		pub, err := wmnats.NewPublisher(wmnats.PublisherConfig{
			URL:       cfg.NATSURL,
			Marshaler: broker.RawHeaderMarshaler{},
			JetStream: wmnats.JetStreamConfig{Disabled: false, AutoProvision: false},
		}, broker.NewSlogAdapter(logger))
		if err != nil {
			return err
		}
		defer func() { _ = pub.Close() }()

		archived, err := q.Redrive(ctx, scopedPool, id, broker.NewWatermillRedriver(pub),
			dlq.WithActor(*actor),
			dlq.WithNote(*note),
		)
		if err != nil {
			return err
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "resolve":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Resolve(ctx, scopedPool, id, dlq.ResolveOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "discard":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Discard(ctx, scopedPool, id, dlq.DiscardOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "scrub":
		var res dlq.ScrubResult
		if err := cqrspostgres.InTx(ctx, scopedPool, func(txCtx context.Context, tx pgx.Tx) error {
			var qErr error
			res, qErr = q.ScrubBySubject(txCtx, tx, *subject)
			return qErr
		}); err != nil {
			return err
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
		return nil

	case "purge":
		if *olderThan <= 0 {
			return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
		}
		var purged int64
		if err := cqrspostgres.InTx(ctx, scopedPool, func(txCtx context.Context, tx pgx.Tx) error {
			var qErr error
			purged, qErr = q.PurgeArchive(txCtx, tx, time.Now().UTC().Add(-*olderThan), *limit)
			return qErr
		}); err != nil {
			return err
		}
		fmt.Printf("purged=%d\n", purged)
		return nil

	default:
		return fmt.Errorf("unknown subcommand %q (%w)", subcmd, errUsage)
	}
}
