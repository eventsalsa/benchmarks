package persistence

import (
	"strings"

	"eventsalsa.dev/encryption/hash"
)

// AccountBlindIndex computes the canonicalized keyed HMAC blind index for
// (routing_number, account_number, currency). Returns nil on empty input so
// callers write SQL NULL rather than HMAC("").
func AccountBlindIndex(hasher *hash.HMACHasher, routingNumber, accountNumber, currency string) *string {
	rn := strings.TrimSpace(routingNumber)
	an := strings.TrimSpace(accountNumber)
	ccy := strings.ToUpper(strings.TrimSpace(currency))
	if rn == "" || an == "" || ccy == "" {
		return nil
	}
	canon := ccy + "|" + rn + "|" + an
	digest := hasher.Hash(canon)
	return &digest
}
