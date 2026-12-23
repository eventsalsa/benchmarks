package subscribers

import "github.com/ThreeDotsLabs/watermill/message"

// Handlers groups the five broker-consumed policy handlers registered on the router.
type Handlers struct {
	CheckoutCopyPolicy     message.NoPublishHandlerFunc
	CopyDispositionPolicy  message.NoPublishHandlerFunc
	LateFeePolicy          message.NoPublishHandlerFunc
	ReturnAuditPolicy      message.NoPublishHandlerFunc
	PatronSuspensionPolicy message.NoPublishHandlerFunc
}
