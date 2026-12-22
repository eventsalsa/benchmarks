package domain

import (
	"crypto/sha1"
	"fmt"
	"time"
)

// LoanReturnedLateNotice is the inbound anti-corruption notice consumed by LateFeePolicy.
type LoanReturnedLateNotice struct {
	CopyID     string
	PatronID   string
	ReturnRef  string
	DaysLate   int64
	FeeCents   int64
	AssessedAt time.Time
}

// LateFeePolicy maps a late-return notice to an AssessLateFee command.
type LateFeePolicy struct{}

// Assess derives the deterministic AssessLateFee command for a late-return notice.
func (LateFeePolicy) Assess(notice LoanReturnedLateNotice) AssessLateFee {
	return AssessLateFee{
		FeeID:       DeriveLateFeeID(notice.CopyID, notice.ReturnRef),
		CopyID:      notice.CopyID,
		PatronID:    notice.PatronID,
		ReturnRef:   notice.ReturnRef,
		DaysLate:    notice.DaysLate,
		AmountCents: notice.FeeCents,
		AssessedAt:  notice.AssessedAt,
	}
}

// lateFeeNamespace is a fixed UUID namespace for deterministic late fee identifiers.
var lateFeeNamespace = [16]byte{
	0x8b, 0x6f, 0x43, 0x1a, 0x52, 0x94, 0x4d, 0x7c,
	0x92, 0x11, 0x3e, 0xd5, 0x6c, 0x0e, 0x6a, 0x0b,
}

// DeriveLateFeeID derives a deterministic UUID v5 from copy_id:return_ref.
func DeriveLateFeeID(copyID, returnRef string) string {
	h := sha1.New()
	_, _ = h.Write(lateFeeNamespace[:])
	_, _ = h.Write([]byte("lending:late_fee:"))
	_, _ = h.Write([]byte(copyID))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(returnRef))
	sum := h.Sum(nil)

	var uuidBytes [16]byte
	copy(uuidBytes[:], sum[:16])
	uuidBytes[6] = (uuidBytes[6] & 0x0f) | 0x50
	uuidBytes[8] = (uuidBytes[8] & 0x3f) | 0x80

	return fmt.Sprintf("%x-%x-%x-%x-%x",
		uuidBytes[0:4], uuidBytes[4:6], uuidBytes[6:8], uuidBytes[8:10], uuidBytes[10:16])
}
