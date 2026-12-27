// Command dlq is the operator management CLI entrypoint for treasury-ledger.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/dlq"

	"github.com/example/treasury-ledger/services/backend/internal/bootstrap"
	"github.com/example/treasury-ledger/services/backend/internal/config"
)

const usage = "usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> [-schema transfers|ledger] [flags]"

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(os.Args[1:], logger); err != nil {
		logger.Error("dlq command failed", "error", err)
		os.Exit(1)
	}
}

func run(args []string, logger *slog.Logger) error {
	if len(args) == 0 {
		return fmt.Errorf("%s", usage)
	}

	subcmd := args[0]
	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	schema := fs.String("schema", "ledger", "Bounded context schema (transfers or ledger)")
	queue := fs.String("queue", "", "Queue name filter")
	idFlag := fs.String("id", "", "Entry UUID")
	actor := fs.String("actor", "", "Operator actor identifier")
	note := fs.String("note", "", "Audit note")
	subject := fs.String("subject", "", "Subject ID for GDPR scrub")
	olderThan := fs.Duration("older-than", 90*24*time.Hour, "Archive purge age threshold")
	limit := fs.Int("limit", 50, "List or purge batch limit")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}

	if subcmd == "purge" && *olderThan <= 0 {
		return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
	}

	cfg, err := config.LoadDLQConfig(os.Getenv)
	if err != nil {
		return err
	}

	q, err := bootstrap.NewSchemaDLQ(*schema)
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL.Value())
	if err != nil {
		return fmt.Errorf("connect postgres: %w", err)
	}
	defer pool.Close()

	switch subcmd {
	case "stats":
		stats, err := q.Stats(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Printf("schema=%s pending=%d redriving=%d queues=%d\n", *schema, stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
		return nil

	case "list":
		entries, err := q.List(ctx, pool, dlq.ListFilter{Queue: *queue, Limit: *limit})
		if err != nil {
			return err
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
		return nil

	case "redrive":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return fmt.Errorf("invalid -id: %w", err)
		}
		if cfg.NATSURL == "" {
			return errors.New("NATS_URL is required for redrive")
		}
		pub, err := bootstrap.NewNATSPublisher(cfg.NATSURL, logger)
		if err != nil {
			return err
		}
		defer func() { _ = pub.Close() }()

		redriver, err := bootstrap.NewSchemaRedriver(*schema, pub)
		if err != nil {
			return err
		}
		archived, err := q.Redrive(ctx, pool, id, redriver, dlq.WithActor(*actor), dlq.WithNote(*note))
		if err != nil {
			return err
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "resolve":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return fmt.Errorf("invalid -id: %w", err)
		}
		archived, err := q.Resolve(ctx, pool, id, dlq.ResolveOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "discard":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return fmt.Errorf("invalid -id: %w", err)
		}
		archived, err := q.Discard(ctx, pool, id, dlq.DiscardOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
		return nil

	case "scrub":
		if *subject == "" {
			return errors.New("-subject is required for scrub")
		}
		res, err := q.ScrubBySubject(ctx, pool, *subject)
		if err != nil {
			return err
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
		return nil

	case "purge":
		purged, err := q.PurgeArchive(ctx, pool, time.Now().UTC().Add(-*olderThan), *limit)
		if err != nil {
			return err
		}
		fmt.Printf("purged=%d\n", purged)
		return nil

	default:
		return fmt.Errorf("unknown subcommand %q (%s)", subcmd, usage)
	}
}
