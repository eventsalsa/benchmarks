package broker

import (
	"github.com/ThreeDotsLabs/watermill"
	"github.com/ThreeDotsLabs/watermill/message"
	"github.com/nats-io/nats.go"
)

const watermillUUIDHeader = "Watermill-Msg-UUID"

// RawHeaderMarshaler preserves raw payload bytes and maps Watermill metadata to NATS headers.
// Raw messages lacking Watermill-Msg-UUID receive a fresh UUID so downstream handlers and DLQ
// entries always have a stable identifier.
type RawHeaderMarshaler struct{}

// Marshal encodes a Watermill message into a raw NATS message with headers.
func (RawHeaderMarshaler) Marshal(topic string, msg *message.Message) (*nats.Msg, error) {
	hdr := make(nats.Header, len(msg.Metadata)+1)
	for k, v := range msg.Metadata {
		hdr.Set(k, v)
	}
	if msg.UUID != "" {
		hdr.Set(watermillUUIDHeader, msg.UUID)
	}
	return &nats.Msg{
		Subject: topic,
		Header:  hdr,
		Data:    msg.Payload,
	}, nil
}

// Unmarshal decodes a NATS message into a Watermill message keeping raw bytes intact.
func (RawHeaderMarshaler) Unmarshal(natsMsg *nats.Msg) (*message.Message, error) {
	msgUUID := ""
	meta := make(message.Metadata, len(natsMsg.Header))
	for k, vals := range natsMsg.Header {
		if len(vals) == 0 {
			continue
		}
		if k == watermillUUIDHeader {
			msgUUID = vals[0]
			continue
		}
		meta.Set(k, vals[0])
	}
	if msgUUID == "" {
		msgUUID = watermill.NewUUID()
	}
	msg := message.NewMessage(msgUUID, natsMsg.Data)
	msg.Metadata = meta
	return msg, nil
}
