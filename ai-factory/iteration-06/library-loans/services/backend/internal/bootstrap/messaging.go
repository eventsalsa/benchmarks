package bootstrap

import (
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/ThreeDotsLabs/watermill/pubsub/gochannel"
	"github.com/jackc/pgx/v5/pgxpool"

	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/messaging"
	"eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/infra/subscribers"
	publicevents "eventsalsa.dev/benchmarks/library-loans/services/backend/internal/component/lending/public/events"
)

func buildRouter(
	logger watermill.LoggerAdapter,
	pool *pgxpool.Pool,
	catalogStore subscribers.CatalogViewsStore,
	lateFeesStore subscribers.LateFeesStore,
	reservationsStore subscribers.ReservationsViewStore,
	opts *appOptions,
) (*message.Router, *gochannel.GoChannel, error) {
	publisher := gochannel.NewGoChannel(gochannel.Config{
		OutputChannelBuffer: 128,
		Persistent:          false,
	}, logger)

	router, err := messaging.NewRouter(logger, publisher)
	if err != nil {
		return nil, nil, err
	}
	if _, err := messaging.NewForwarder(router, publisher, pool, logger); err != nil {
		return nil, nil, err
	}

	addHandler := func(name, topic string, handler message.NoPublishHandlerFunc) {
		wrapped := messaging.WrapHandler(name, topic, handler, opts.handlerWrappers)
		router.AddConsumerHandler(name, topic, publisher, wrapped)
	}

	catalogSubscriber := subscribers.NewCatalogViewsSubscriber(catalogStore)
	addHandler("catalog_views.copy_registered", publicevents.TopicCopyRegistered, catalogSubscriber.HandleCopyRegistered)
	addHandler("catalog_views.copy_checked_out", publicevents.TopicCopyCheckedOut, catalogSubscriber.HandleCopyCheckedOut)
	addHandler("catalog_views.loan_returned", publicevents.TopicLoanReturned, catalogSubscriber.HandleLoanReturned)
	addHandler("catalog_views.reservation_ready", publicevents.TopicReservationReady, catalogSubscriber.HandleReservationReady)
	addHandler("catalog_views.reservation_cancelled", publicevents.TopicReservationCancelled, catalogSubscriber.HandleReservationCancelled)

	lateFeesSubscriber := subscribers.NewLateFeesSubscriber(lateFeesStore)
	addHandler("late_fees.late_fee_assessed", publicevents.TopicLateFeeAssessed, lateFeesSubscriber.HandleLateFeeAssessed)

	reservationsSubscriber := subscribers.NewReservationsViewSubscriber(reservationsStore)
	addHandler("reservations_view.copy_reserved", publicevents.TopicCopyReserved, reservationsSubscriber.HandleCopyReserved)
	addHandler("reservations_view.reservation_cancelled", publicevents.TopicReservationCancelled, reservationsSubscriber.HandleReservationCancelled)
	addHandler("reservations_view.reservation_ready", publicevents.TopicReservationReady, reservationsSubscriber.HandleReservationReady)

	dlqHandler := opts.dlqHandler
	if dlqHandler == nil {
		dlqHandler = acknowledgeHandler
	}
	addHandler("lending_dlq", publicevents.TopicDLQ, dlqHandler)

	return router, publisher, nil
}

func acknowledgeHandler(*message.Message) error {
	return nil
}
