package domain

import (
	"crypto/sha1" // #nosec G505 -- RFC 9562 UUIDv5 namespace hashing (non-security identifier derivation)
	"uuid"
)

var settlementEntryNamespace = uuid.MustParse("6ba7b810-9dad-11d1-80b4-00c04fd430c8")

// EntryIDForTransfer deterministically derives a UUIDv5 journal entry ID from a transfer ID
// so duplicate settled-transfer deliveries always target the same JournalEntry stream.
func EntryIDForTransfer(transferID uuid.UUID) uuid.UUID {
	h := sha1.New() // #nosec G401 -- RFC 9562 UUIDv5
	h.Write(settlementEntryNamespace[:])
	h.Write([]byte("ledger:settlement-entry:"))
	h.Write(transferID[:])
	sum := h.Sum(nil)
	var id uuid.UUID
	copy(id[:], sum[:16])
	id[6] = (id[6] & 0x0f) | 0x50 // version 5
	id[8] = (id[8] & 0x3f) | 0x80 // RFC 4122 variant
	return id
}
