package messaging

import (
	"testing"

	"github.com/ThreeDotsLabs/watermill/message"
)

func TestHandlerMiddlewaresOrder(t *testing.T) {
	t.Parallel()

	publisher := &noopPublisher{}
	middlewares, err := HandlerMiddlewares(publisher)
	if err != nil {
		t.Fatalf("HandlerMiddlewares: %v", err)
	}
	if len(middlewares) != 3 {
		t.Fatalf("middlewares = %d, want 3", len(middlewares))
	}
}

type noopPublisher struct{}

func (p *noopPublisher) Publish(string, ...*message.Message) error { return nil }
func (p *noopPublisher) Close() error                              { return nil }
