package bootstrap

import (
	"net/http"
	"time"

	transfersgateways "example.com/treasury-ledger/internal/component/transfers/infra/gateways"
)

func newPaymentGateway(cfg Config, hooks Hooks) *transfersgateways.PaymentProviderGateway {
	client := &http.Client{Timeout: 10 * time.Second}
	if hooks.PaymentProviderHTTPClient != nil {
		client = hooks.PaymentProviderHTTPClient(client)
	}
	return transfersgateways.NewPaymentProviderGateway(cfg.PaymentProviderURL, cfg.PaymentProviderAPIKey, client)
}

func newNotifierGateway(cfg Config, hooks Hooks) *transfersgateways.CustomerNotifierGateway {
	client := &http.Client{Timeout: 10 * time.Second}
	if hooks.CustomerNotifierHTTPClient != nil {
		client = hooks.CustomerNotifierHTTPClient(client)
	}
	return transfersgateways.NewCustomerNotifierGateway(cfg.CustomerNotifierURL, cfg.CustomerNotifierAPIKey, client)
}
