package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"
	"uuid"

	"github.com/ThreeDotsLabs/watermill"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	"github.com/example/library-loans/services/backend/internal/bootstrap"
	"github.com/example/library-loans/services/backend/internal/config"
	"github.com/example/library-loans/services/backend/internal/shared/dlqhook"
)

var allowedSchemas = map[string]bool{
	"patrons": true,
	"catalog": true,
	"loans":   true,
	"fines":   true,
	"audit":   true,
}

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dlq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> -schema <bc> [flags]")
	}

	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	schema := fs.String("schema", "", "Bounded context schema (patrons|catalog|loans|fines|audit)")
	queue := fs.String("queue", "", "Queue name filter")
	idFlag := fs.String("id", "", "Entry UUID")
	actor := fs.String("actor", "", "Operator actor identifier")
	note := fs.String("note", "", "Audit note")
	subject := fs.String("subject", "", "Subject ID for GDPR scrub")
	olderThan := fs.Duration("older-than", 90*24*time.Hour, "Archive purge age threshold")
	limit := fs.Int("limit", 50, "List or purge batch limit")
	if parseErr := fs.Parse(args[1:]); parseErr != nil {
		return parseErr
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}
	if !allowedSchemas[*schema] {
		return fmt.Errorf("invalid or missing -schema %q (must be one of patrons, catalog, loans, fines, audit)", *schema)
	}
	if args[0] == "purge" && *olderThan <= 0 {
		return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
	}

	cfg, err := config.LoadDLQConfig()
	if err != nil {
		return fmt.Errorf("load dlq config: %w", err)
	}

	ctx := context.Background()
	pool, err := bootstrap.NewPGXPool(ctx, cfg.DatabaseURL.Expose(), 4)
	if err != nil {
		return err
	}
	defer pool.Close()

	q, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable(*schema+".dlq_entries"),
		dlqpostgres.WithArchiveTable(*schema+".dlq_archive"),
	)
	if err != nil {
		return err
	}

	switch args[0] {
	case "stats":
		stats, statsErr := q.Stats(ctx, pool)
		if statsErr != nil {
			return statsErr
		}
		fmt.Printf("schema=%s pending=%d redriving=%d queues=%d\n", *schema, stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
	case "list":
		entries, listErr := q.List(ctx, pool, dlq.ListFilter{Queue: *queue, Limit: *limit})
		if listErr != nil {
			return listErr
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
	case "redrive":
		id, parseErr := uuid.Parse(*idFlag)
		if parseErr != nil {
			return fmt.Errorf("invalid -id: %w", parseErr)
		}
		if cfg.NATSURL.IsEmpty() {
			return fmt.Errorf("NATS_URL is required for redrive")
		}
		pub, pubErr := bootstrap.NewNATSPublisher(cfg.NATSURL.Expose(), watermill.NopLogger{})
		if pubErr != nil {
			return fmt.Errorf("create nats publisher: %w", pubErr)
		}
		defer func() { _ = pub.Close() }()
		archived, redriveErr := q.Redrive(ctx, pool, id, dlqhook.NewWatermillRedriver(pub), dlq.WithActor(*actor), dlq.WithNote(*note))
		if redriveErr != nil {
			return redriveErr
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
	case "resolve":
		id, parseErr := uuid.Parse(*idFlag)
		if parseErr != nil {
			return fmt.Errorf("invalid -id: %w", parseErr)
		}
		archived, resErr := q.Resolve(ctx, pool, id, dlq.ResolveOptions{Actor: *actor, Note: *note})
		if resErr != nil {
			return resErr
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
	case "discard":
		id, parseErr := uuid.Parse(*idFlag)
		if parseErr != nil {
			return fmt.Errorf("invalid -id: %w", parseErr)
		}
		archived, discErr := q.Discard(ctx, pool, id, dlq.DiscardOptions{Actor: *actor, Note: *note})
		if discErr != nil {
			return discErr
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
	case "scrub":
		res, scrubErr := q.ScrubBySubject(ctx, pool, *subject)
		if scrubErr != nil {
			return scrubErr
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
	case "purge":
		purged, purgeErr := q.PurgeArchive(ctx, pool, time.Now().UTC().Add(-*olderThan), *limit)
		if purgeErr != nil {
			return purgeErr
		}
		fmt.Printf("purged=%d\n", purged)
	default:
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
	return nil
}
