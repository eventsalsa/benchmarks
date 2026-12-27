package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	"github.com/example/clinic-queue/services/backend/internal/bootstrap"
	"github.com/example/clinic-queue/services/backend/internal/config"
)

const defaultPurgeAge = 90 * 24 * time.Hour

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dlq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> [flags]")
	}

	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	queue := fs.String("queue", "", "Queue name filter")
	idFlag := fs.String("id", "", "Entry UUID")
	actor := fs.String("actor", "", "Operator actor identifier")
	note := fs.String("note", "", "Audit note")
	subject := fs.String("subject", "", "Subject ID for GDPR scrub")
	olderThan := fs.Duration("older-than", defaultPurgeAge, "Archive purge age threshold")
	limit := fs.Int("limit", dlq.DefaultListLimit, "List or purge batch limit")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	if args[0] == "purge" && *olderThan <= 0 {
		return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
	}

	cfg, err := config.LoadDLQ()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: cfg.LogLevel}))
	logger.Debug("starting dlq command", "cmd", args[0], "config", cfg.String())

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL.Value())
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	q, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable(cfg.EntriesTable),
		dlqpostgres.WithArchiveTable(cfg.ArchiveTable),
	)
	if err != nil {
		return fmt.Errorf("init dlq store: %w", err)
	}

	return dispatch(ctx, args[0], cfg, logger, pool, q, *queue, *idFlag, *actor, *note, *subject, *olderThan, *limit)
}

func dispatch(
	ctx context.Context,
	cmd string,
	cfg config.DLQConfig,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	q *dlqpostgres.DLQ,
	queue, idFlag, actor, note, subject string,
	olderThan time.Duration,
	limit int,
) error {
	switch cmd {
	case "stats":
		stats, err := q.Stats(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Printf("pending=%d redriving=%d queues=%d\n", stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
		return nil
	case "list":
		entries, err := q.List(ctx, pool, dlq.ListFilter{Queue: queue, Limit: limit})
		if err != nil {
			return err
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
		return nil
	case "redrive":
		id, err := uuid.Parse(idFlag)
		if err != nil {
			return fmt.Errorf("parse -id: %w", err)
		}
		if cfg.NATSURL.Value() == "" {
			return config.ErrMissingNATSURL
		}
		redriver, closePub, err := bootstrap.NewNATSRedriver(cfg.Schema, cfg.NATSURL.Value(), logger)
		if err != nil {
			return err
		}
		defer func() { _ = closePub() }()
		archived, err := q.Redrive(ctx, pool, id, redriver, dlq.WithActor(actor), dlq.WithNote(note))
		if err != nil {
			return err
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
		return nil
	case "resolve":
		id, err := uuid.Parse(idFlag)
		if err != nil {
			return fmt.Errorf("parse -id: %w", err)
		}
		archived, err := q.Resolve(ctx, pool, id, dlq.ResolveOptions{Actor: actor, Note: note})
		if err != nil {
			return err
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
		return nil
	case "discard":
		id, err := uuid.Parse(idFlag)
		if err != nil {
			return fmt.Errorf("parse -id: %w", err)
		}
		archived, err := q.Discard(ctx, pool, id, dlq.DiscardOptions{Actor: actor, Note: note})
		if err != nil {
			return err
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
		return nil
	case "scrub":
		if subject == "" {
			return fmt.Errorf("-subject is required")
		}
		res, err := q.ScrubBySubject(ctx, pool, subject)
		if err != nil {
			return err
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
		return nil
	case "purge":
		purged, err := q.PurgeArchive(ctx, pool, time.Now().UTC().Add(-olderThan), limit)
		if err != nil {
			return err
		}
		fmt.Printf("purged=%d\n", purged)
		return nil
	default:
		return fmt.Errorf("unknown subcommand %q", cmd)
	}
}
