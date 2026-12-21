//go:build integration

package integration_test

import (
	"context"
	"sync"

	"github.com/ThreeDotsLabs/watermill/message"
)

const deadLetterTopicName = "clinic-queue.dead-letter"

var (
	rawBrokerPublisher message.Publisher
	deadLetterMu       sync.Mutex
	deadLetterMessages []*message.Message
)

func subscribeDeadLetter(inner message.Subscriber) {
	ch, err := inner.Subscribe(context.Background(), deadLetterTopicName)
	if err != nil {
		panic("integration_test: subscribe dead-letter topic: " + err.Error())
	}
	go func() {
		for msg := range ch {
			deadLetterMu.Lock()
			deadLetterMessages = append(deadLetterMessages, msg.Copy())
			deadLetterMu.Unlock()
			msg.Ack()
		}
	}()
}

func deadLetterCopies() []*message.Message {
	deadLetterMu.Lock()
	defer deadLetterMu.Unlock()
	out := make([]*message.Message, len(deadLetterMessages))
	copy(out, deadLetterMessages)
	return out
}
