package public

import "context"

// KioskTokenService manages non-tombstoned reusable kiosk intake tokens.
type KioskTokenService interface {
	Issue(ctx context.Context, req *IssueKioskTokenRequest) (*IssueKioskTokenResponse, error)
	Rotate(ctx context.Context, req *RotateKioskTokenRequest) (*RotateKioskTokenResponse, error)
	Get(ctx context.Context, req *GetKioskTokenRequest) (*GetKioskTokenResponse, error)
	Revoke(ctx context.Context, req *RevokeKioskTokenRequest) (*RevokeKioskTokenResponse, error)
}
