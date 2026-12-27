package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"eventsalsa.dev/dlq"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/infra/msgkit"
	"github.com/example/library-loans/services/backend/internal/shared/infra/schemaiso"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dlq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> -bc <schema> [flags]")
	}
	subcmd := args[0]
	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	bc := fs.String("bc", "", "Bounded context schema (patrons, catalog, lending, billing, audit)")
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
	if subcmd == "purge" && *olderThan <= 0 {
		return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
	}

	cfg, err := config.LoadDLQ()
	if err != nil {
		return err
	}
	q, err := bootstrap.NewDLQStore(*bc)
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := bootstrap.NewPool(ctx, cfg.DatabaseRWURL.Expose(), bootstrap.PoolOptions{MaxConns: 4, MinConns: 1, IdleTxTimeout: cfg.IdleTxTimeout})
	if err != nil {
		return err
	}
	defer pool.Close()

	rwDB, err := schemaiso.NewRoleScopedPool(pool, *bc+"_rw")
	if err != nil {
		return err
	}

	switch subcmd {
	case "stats":
		var stats dlq.Stats
		err = schemaiso.InReadTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var sErr error
			stats, sErr = q.Stats(txCtx, tx)
			return sErr
		})
		if err != nil {
			return err
		}
		fmt.Printf("pending=%d redriving=%d queues=%d\n", stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
	case "list":
		var entries []dlq.Entry
		err = schemaiso.InReadTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var lErr error
			entries, lErr = q.List(txCtx, tx, dlq.ListFilter{Queue: *queue, Limit: *limit})
			return lErr
		})
		if err != nil {
			return err
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
	case "redrive":
		if cfg.NATSURL == "" {
			return fmt.Errorf("NATS_URL is required for redrive")
		}
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		nc, err := msgkit.ConnectNATS(cfg.NATSURL)
		if err != nil {
			return err
		}
		defer nc.Close()
		wmLogger := msgkit.NewWatermillSlogLogger(slog.Default())
		pub, err := msgkit.NewJetStreamPublisher(nc, wmLogger)
		if err != nil {
			return err
		}
		defer func() { _ = pub.Close() }()
		archived, err := q.Redrive(ctx, rwDB, id, msgkit.NewWatermillRedriver(pub), dlq.WithActor(*actor), dlq.WithNote(*note))
		if err != nil {
			return err
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
	case "resolve":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Resolve(ctx, rwDB, id, dlq.ResolveOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
	case "discard":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Discard(ctx, rwDB, id, dlq.DiscardOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
	case "scrub":
		if *subject == "" {
			return fmt.Errorf("-subject is required")
		}
		var res dlq.ScrubResult
		err = schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var sErr error
			res, sErr = q.ScrubBySubject(txCtx, tx, *subject)
			return sErr
		})
		if err != nil {
			return err
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
	case "purge":
		var purged int64
		err = schemaiso.InTx(ctx, rwDB, func(txCtx context.Context, tx pgx.Tx) error {
			var pErr error
			purged, pErr = q.PurgeArchive(txCtx, tx, time.Now().UTC().Add(-*olderThan), *limit)
			return pErr
		})
		if err != nil {
			return err
		}
		fmt.Printf("purged=%d\n", purged)
	default:
		return fmt.Errorf("unknown subcommand %q", subcmd)
	}
	return nil
}
