package messaging_test

import (
	"bytes"
	"context"
	"errors"
	"testing"

	cqrsmessaging "eventsalsa.dev/cqrs/messaging"
	"eventsalsa.dev/encryption/cipher/aesgcm"
	"eventsalsa.dev/encryption/envelope"
	"eventsalsa.dev/encryption/kek"
	"eventsalsa.dev/encryption/kek/local"

	consultmessaging "clinic-queue/backend/internal/component/consultation/infra/messaging"
	recepmessaging "clinic-queue/backend/internal/component/reception/infra/messaging"
	publicevents "clinic-queue/backend/internal/component/reception/public/events"
)

func newTransitEnvelope(t *testing.T) *envelope.Envelope {
	t.Helper()
	wrapper, err := local.NewWrapper("transit-kek-1", bytes.Repeat([]byte{0x2a}, 32))
	if err != nil {
		t.Fatalf("new wrapper: %v", err)
	}
	keyring, err := kek.NewKeyring("transit-kek-1", wrapper)
	if err != nil {
		t.Fatalf("new keyring: %v", err)
	}
	return envelope.New(keyring, aesgcm.New())
}

func sealedFor(t *testing.T, env *envelope.Envelope, plaintext, aad []byte) *publicevents.SealedPayload {
	t.Helper()
	blob, err := env.Seal(context.Background(), plaintext, aad)
	if err != nil {
		t.Fatalf("seal: %v", err)
	}
	return &publicevents.SealedPayload{
		Algorithm:  publicevents.SealedPayloadAlgorithmAES256GCM,
		KekId:      blob.KEKID,
		WrappedDek: blob.WrappedDEK,
		Ciphertext: blob.Ciphertext,
	}
}

func TestSealedPayloadRoundTripAndTopicIndependentAAD(t *testing.T) {
	env := newTransitEnvelope(t)
	eventID := "6f1b3c9a-8a54-4f5b-9f0e-4d5e6f7a8b9c"
	contractType := publicevents.ContractTypePatientCalledV1
	plaintext := []byte("sealed display name")

	receiverAAD, err := consultmessaging.BuildReceptionAAD(eventID, contractType)
	if err != nil {
		t.Fatalf("build receiver AAD: %v", err)
	}
	producerAAD, err := recepmessaging.BuildContractAAD(eventID, contractType)
	if err != nil {
		t.Fatalf("build producer AAD: %v", err)
	}
	expectedAAD, err := cqrsmessaging.BuildAAD(eventID, contractType, "reception")
	if err != nil {
		t.Fatalf("build canonical AAD: %v", err)
	}
	if !bytes.Equal(receiverAAD, expectedAAD) || !bytes.Equal(producerAAD, expectedAAD) {
		t.Fatalf("producer and receiver must recompute identical canonical AAD")
	}
	if bytes.Contains(receiverAAD, []byte(publicevents.TopicPatientCalledV1)) {
		t.Fatalf("AAD must exclude the physical topic name")
	}

	sealed := sealedFor(t, env, plaintext, receiverAAD)
	opened, err := consultmessaging.OpenSealedPayload(context.Background(), env, sealed, producerAAD)
	if err != nil {
		t.Fatalf("open sealed payload: %v", err)
	}
	if !bytes.Equal(opened, plaintext) {
		t.Fatalf("got %q, want %q", opened, plaintext)
	}

	allowed := consultmessaging.AllowedSealedAlgorithms()
	if len(allowed) != 1 || allowed[0] != publicevents.SealedPayloadAlgorithmAES256GCM {
		t.Fatalf("unexpected allowlist: %v", allowed)
	}
}

func TestOpenSealedPayloadRejectsUnsupportedAlgorithm(t *testing.T) {
	env := newTransitEnvelope(t)
	aad, err := consultmessaging.BuildReceptionAAD("evt-1", publicevents.ContractTypePatientCalledV1)
	if err != nil {
		t.Fatalf("build AAD: %v", err)
	}
	sealed := sealedFor(t, env, []byte("payload"), aad)

	for _, algorithm := range []string{"", "aes-128-cbc", "chacha20-poly1305"} {
		candidate := &publicevents.SealedPayload{
			Algorithm:  algorithm,
			KekId:      sealed.KekId,
			WrappedDek: sealed.WrappedDek,
			Ciphertext: sealed.Ciphertext,
		}
		if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, candidate, aad); !errors.Is(err, consultmessaging.ErrUnsupportedAlgorithm) {
			t.Fatalf("algorithm %q: got %v, want ErrUnsupportedAlgorithm", algorithm, err)
		}
	}
}

func TestOpenSealedPayloadRejectsMalformedContractFields(t *testing.T) {
	env := newTransitEnvelope(t)
	aad, err := consultmessaging.BuildReceptionAAD("evt-1", publicevents.ContractTypePatientCalledV1)
	if err != nil {
		t.Fatalf("build AAD: %v", err)
	}
	valid := sealedFor(t, env, []byte("payload"), aad)

	cases := map[string]*publicevents.SealedPayload{
		"nil payload":    nil,
		"missing kek":    {Algorithm: valid.Algorithm, WrappedDek: valid.WrappedDek, Ciphertext: valid.Ciphertext},
		"missing dek":    {Algorithm: valid.Algorithm, KekId: valid.KekId, Ciphertext: valid.Ciphertext},
		"missing cipher": {Algorithm: valid.Algorithm, KekId: valid.KekId, WrappedDek: valid.WrappedDek},
		"bad algorithm":  {Algorithm: "unknown", KekId: valid.KekId, WrappedDek: valid.WrappedDek, Ciphertext: valid.Ciphertext},
	}
	for name, payload := range cases {
		if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, payload, aad); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestOpenSealedPayloadRejectsWrongAADAndTamperedCiphertext(t *testing.T) {
	env := newTransitEnvelope(t)
	eventID := "evt-1"
	contractType := publicevents.ContractTypePatientCalledV1
	aad, err := consultmessaging.BuildReceptionAAD(eventID, contractType)
	if err != nil {
		t.Fatalf("build AAD: %v", err)
	}
	sealed := sealedFor(t, env, []byte("payload"), aad)

	wrongAAD, err := consultmessaging.BuildReceptionAAD("evt-2", contractType)
	if err != nil {
		t.Fatalf("build wrong AAD: %v", err)
	}
	if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, sealed, wrongAAD); err == nil {
		t.Fatal("expected wrong AAD to fail")
	}

	topicAAD, err := cqrsmessaging.BuildAAD(eventID, contractType, "reception/"+publicevents.TopicPatientCalledV1)
	if err != nil {
		t.Fatalf("build topic-laden AAD: %v", err)
	}
	if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, sealed, topicAAD); err == nil {
		t.Fatal("expected topic-laden AAD to fail")
	}

	tamperedCiphertext := append([]byte(nil), sealed.Ciphertext...)
	tamperedCiphertext[len(tamperedCiphertext)-1] ^= 0xff
	tampered := &publicevents.SealedPayload{
		Algorithm:  sealed.Algorithm,
		KekId:      sealed.KekId,
		WrappedDek: sealed.WrappedDek,
		Ciphertext: tamperedCiphertext,
	}
	if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, tampered, aad); err == nil {
		t.Fatal("expected tampered ciphertext to fail")
	}

	tamperedDEKValue := append([]byte(nil), sealed.WrappedDek...)
	tamperedDEKValue[0] ^= 0xff
	tamperedDEK := &publicevents.SealedPayload{
		Algorithm:  sealed.Algorithm,
		KekId:      sealed.KekId,
		WrappedDek: tamperedDEKValue,
		Ciphertext: sealed.Ciphertext,
	}
	if _, err := consultmessaging.OpenSealedPayload(context.Background(), env, tamperedDEK, aad); err == nil {
		t.Fatal("expected tampered wrapped DEK to fail")
	}
}

func TestParseOuterMetadataRequiresEncryptionNone(t *testing.T) {
	metadata, err := recepmessaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
		"trace-1",
		"cause-1",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	if got := metadata.Get(cqrsmessaging.MetaEncryption); got != string(cqrsmessaging.EncryptionNone) {
		t.Fatalf("outer MetaEncryption = %q, want %q", got, cqrsmessaging.EncryptionNone)
	}
	envelope, err := consultmessaging.ParseOuterMetadata(metadata)
	if err != nil {
		t.Fatalf("parse outer metadata: %v", err)
	}
	if envelope.Encryption != cqrsmessaging.EncryptionNone {
		t.Fatalf("parsed encryption = %q, want none", envelope.Encryption)
	}

	transit, err := recepmessaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
		"trace-1",
		"cause-1",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	transit.Set(cqrsmessaging.MetaEncryption, string(cqrsmessaging.EncryptionTransit))
	if _, err := consultmessaging.ParseOuterMetadata(transit); err == nil {
		t.Fatal("expected non-none outer encryption metadata to be rejected")
	}

	missingHeader, err := recepmessaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
		"trace-1",
		"cause-1",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	delete(missingHeader, cqrsmessaging.MetaEncryption)
	if _, err := consultmessaging.ParseOuterMetadata(missingHeader); err == nil {
		t.Fatal("expected absent MetaEncryption header to be rejected")
	}

	unexpectedHeader, err := recepmessaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
		"trace-1",
		"cause-1",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	unexpectedHeader.Set(cqrsmessaging.MetaEncryption, "plaintext")
	if _, err := consultmessaging.ParseOuterMetadata(unexpectedHeader); err == nil {
		t.Fatal("expected unexpected MetaEncryption value to be rejected")
	}
}

func TestValidateContractMetadataRejectsDrift(t *testing.T) {
	metadata, err := recepmessaging.NewContractMetadata(
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
		"trace-1",
		"cause-1",
	)
	if err != nil {
		t.Fatalf("build metadata: %v", err)
	}
	outer, err := consultmessaging.ParseOuterMetadata(metadata)
	if err != nil {
		t.Fatalf("parse metadata: %v", err)
	}
	if err := consultmessaging.ValidateContractMetadata(
		outer,
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
	); err != nil {
		t.Fatalf("valid metadata rejected: %v", err)
	}
	if err := consultmessaging.ValidateContractMetadata(
		outer,
		publicevents.ContractTypePatientErasedV1,
		"evt-1",
	); err == nil {
		t.Fatal("expected mismatched type to be rejected")
	}
	if err := consultmessaging.ValidateContractMetadata(
		outer,
		publicevents.ContractTypePatientCalledV1,
		"evt-2",
	); err == nil {
		t.Fatal("expected mismatched event_id to be rejected")
	}
	wrongBC := outer
	wrongBC.BC = "consultation"
	if err := consultmessaging.ValidateContractMetadata(
		wrongBC,
		publicevents.ContractTypePatientCalledV1,
		"evt-1",
	); err == nil {
		t.Fatal("expected mismatched bc to be rejected")
	}
}
