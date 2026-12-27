// Command dlq is the operator CLI for managing durable PostgreSQL dead-letter
// queues (stats, list, redrive, resolve, discard, scrub, purge) across reception
// and consultations using a real NATS JetStream redriver.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/ThreeDotsLabs/watermill"
	watermillnats "github.com/ThreeDotsLabs/watermill-nats/v2/pkg/nats"
	"github.com/jackc/pgx/v5/pgxpool"
	"uuid"

	"eventsalsa.dev/dlq"
	dlqpostgres "eventsalsa.dev/dlq/postgres"

	"github.com/example/clinic-queue/services/backend/internal/config"
	"github.com/example/clinic-queue/services/backend/internal/platform/dlqredrive"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "dlq: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errorsUsage()
	}

	subcmd := args[0]
	fs := flag.NewFlagSet(subcmd, flag.ContinueOnError)
	schema := fs.String("schema", "consultations", "Bounded context schema (reception or consultations)")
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

	switch *schema {
	case "reception", "consultations":
	default:
		return fmt.Errorf("unsupported -schema %q (must be reception or consultations)", *schema)
	}

	switch subcmd {
	case "stats", "list", "redrive", "resolve", "discard", "scrub", "purge":
	default:
		return fmt.Errorf("unknown subcommand %q\n%w", subcmd, errorsUsage())
	}

	if subcmd == "purge" && *olderThan <= 0 {
		return fmt.Errorf("-older-than must be > 0 (got %s)", *olderThan)
	}
	if (subcmd == "list" || subcmd == "purge") && *limit <= 0 {
		return fmt.Errorf("-limit must be > 0 (got %d)", *limit)
	}

	cfg, err := config.LoadDLQ()
	if err != nil {
		return err
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL.Expose())
	if err != nil {
		return fmt.Errorf("connect database: %w", err)
	}
	defer pool.Close()

	q, err := dlqpostgres.New(
		dlqpostgres.WithEntriesTable(*schema+".dlq_entries"),
		dlqpostgres.WithArchiveTable(*schema+".dlq_archive"),
	)
	if err != nil {
		return err
	}

	switch subcmd {
	case "stats":
		stats, err := q.Stats(ctx, pool)
		if err != nil {
			return err
		}
		fmt.Printf("schema=%s pending=%d redriving=%d queues=%d\n", *schema, stats.TotalPending, stats.TotalRedriving, len(stats.Queues))
	case "list":
		entries, err := q.List(ctx, pool, dlq.ListFilter{Queue: *queue, Limit: *limit})
		if err != nil {
			return err
		}
		for i := range entries {
			fmt.Printf("%s\t%s\t%s\t%s\n", entries[i].ID, entries[i].Queue, entries[i].Status, entries[i].ErrorClass)
		}
	case "redrive":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		pub, err := watermillnats.NewPublisher(watermillnats.PublisherConfig{
			URL:       cfg.NATSURL.Expose(),
			Marshaler: &watermillnats.NATSMarshaler{},
			JetStream: watermillnats.JetStreamConfig{
				Disabled:      false,
				AutoProvision: false,
				TrackMsgID:    true,
			},
		}, watermill.NopLogger{})
		if err != nil {
			return fmt.Errorf("create nats redrive publisher: %w", err)
		}
		defer func() { _ = pub.Close() }()

		archived, err := q.Redrive(ctx, pool, id, dlqredrive.NewWatermillRedriver(pub), dlq.WithActor(*actor), dlq.WithNote(*note))
		if err != nil {
			return err
		}
		fmt.Printf("redriven %s (%s)\n", archived.ID, archived.Outcome)
	case "resolve":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Resolve(ctx, pool, id, dlq.ResolveOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("resolved %s (%s)\n", archived.ID, archived.Outcome)
	case "discard":
		id, err := uuid.Parse(*idFlag)
		if err != nil {
			return err
		}
		archived, err := q.Discard(ctx, pool, id, dlq.DiscardOptions{Actor: *actor, Note: *note})
		if err != nil {
			return err
		}
		fmt.Printf("discarded %s (%s)\n", archived.ID, archived.Outcome)
	case "scrub":
		res, err := q.ScrubBySubject(ctx, pool, *subject)
		if err != nil {
			return err
		}
		fmt.Printf("scrubbed entries=%d archive=%d\n", res.EntriesScrubbed, res.ArchiveScrubbed)
	case "purge":
		purged, err := q.PurgeArchive(ctx, pool, time.Now().UTC().Add(-*olderThan), *limit)
		if err != nil {
			return err
		}
		fmt.Printf("purged=%d\n", purged)
	}
	return nil
}

func errorsUsage() error {
	return fmt.Errorf("usage: dlq <stats|list|redrive|resolve|discard|scrub|purge> [-schema reception|consultations] [flags]")
}
