package provider

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

type opcTransport func(*http.Request) (*http.Response, error)

func (f opcTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestOPCPayCheckout(t *testing.T) {
	ctx := context.Background()
	_, err := NewOPCPay(nil)
	require.Error(t, err)
	t.Setenv("opcpay_api_key", "test-key")
	p, err := NewOPCPay(map[string]string{"projectId": "proj"})
	require.NoError(t, err)
	const sku = `{"sku_id":"s10","price":"10.00","currency":"CNY","quota_unit":"POINT","quota_amount":10,"billing_mode":"QUANTITY"}`
	const link = "alipays://platformapi/startapp?appId=2021006180624128&page=pages/order/index?purchaseLinkId=test"
	const paid = `{"status":"PAID","project_id":"proj","user_id":"42","idempotency_key":"ord","trade_no":"txn","checked_at":"2026-12-01T00:00:00Z"}`
	const receipt = `{"status":"SUCCEEDED","confirmed":true,"idempotency_key":"credit-ord","consumed":10,"quota_unit":"POINT"}`
	tx, consumed, purchaseURL := paid, receipt, link
	calls := 0
	enabled, granted, lost := true, true, false
	previous := ""
	p.client.Transport = opcTransport(func(r *http.Request) (*http.Response, error) {
		require.Equal(t, "https://ai6666.com", r.URL.Scheme+"://"+r.URL.Host)
		require.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))
		var body map[string]any
		if r.Method == "POST" {
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			require.Equal(t, "42", body["user_id"])
		}
		var data string
		switch strings.TrimPrefix(r.URL.Path, "/opcpay/api/pay/v1") {
		case "/capabilities":
			data = `{"provider_configured":true,"capabilities":{"entitlement_query":true,"purchase_entry":true,"transaction_query":true,"consumption":true}}`
			if !enabled {
				data = "{}"
			}
		case "/access":
			data = `{"access_granted":true,"requires_consumption":true,"quota_unit":"POINT","remaining":10}`
			if !granted {
				data = `{"access_granted":false,"decision":"PURCHASE_REQUIRED"}`
			}
		case "/consumption":
			require.Equal(t, "credit-ord", body["idempotency_key"])
			if previous == "" {
				return &http.Response{StatusCode: 404, Body: io.NopCloser(strings.NewReader(`{"error_code":"NOT_FOUND"}`))}, nil
			}
			data = previous
		case "/product":
			data = `{"capability_status":"ENABLED","billing_mode":"QUANTITY","charging_options":[` + sku + `]}`
		case "/purchase":
			require.Equal(t, "s10", body["sku_id"])
			require.Equal(t, "ord", body["idempotency_key"])
			data = `{"status":"READY","idempotency_key":"ord","purchase_url":"` + purchaseURL + `","charging_option":` + sku + `}`
		case "/transactions/query":
			require.Equal(t, "ord", body["idempotency_key"])
			data = tx
		case "/consume":
			calls++
			require.Equal(t, "credit-ord", body["idempotency_key"])
			require.Equal(t, 10.0, body["amount"])
			if lost {
				previous = receipt
				return nil, context.DeadlineExceeded
			}
			data = consumed
		default:
			t.Fatalf("unexpected endpoint %s", r.URL.Path)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	enabled = false
	_, err = p.Checkout(ctx, 42)
	require.Error(t, err)
	enabled = true
	granted = false
	catalog, err := p.Checkout(ctx, 42)
	require.NoError(t, err)
	require.Equal(t, "PURCHASE_REQUIRED", catalog.Access.Decision)
	req := payment.CreatePaymentRequest{QueryReference: catalog.Options[0].Reference(42, "ord", "proj"), PaymentType: "opcpay", UserID: 42, OrderID: "ord", Amount: "9.99"}
	_, err = p.CreatePayment(ctx, req)
	require.Error(t, err)
	req.Amount = "10"
	purchaseURL = "https://example.org"
	_, err = p.CreatePayment(ctx, req)
	require.Error(t, err)
	purchaseURL = link
	result, err := p.CreatePayment(ctx, req)
	require.NoError(t, err)
	require.Equal(t, link, result.QRCode)
	require.Equal(t, link, result.PayURL)
	require.NotContains(t, req.QueryReference, "test-key")
	query := func() (*payment.QueryOrderResponse, error) { return p.QueryOrder(ctx, req.QueryReference) }
	for _, s := range []string{"PENDING", "REFUNDED", "UNKNOWN"} {
		tx = strings.Replace(paid, "PAID", s, 1)
		got, err := query()
		require.NoError(t, err)
		if s == "UNKNOWN" {
			s = "PENDING"
		}
		require.Equal(t, strings.ToLower(s), got.Status)
	}
	for _, wrong := range []string{"42\"", "ord\"", "proj\""} {
		tx = strings.Replace(paid, wrong, "wrong\"", 1)
		_, err = query()
		require.Error(t, err)
	}
	require.Zero(t, calls)
	tx = paid
	_, err = query()
	require.Error(t, err)
	require.Zero(t, calls)
	granted = true
	for _, wrong := range []string{"true", "POINT", "credit-ord", ":10"} {
		consumed = strings.Replace(receipt, wrong, map[string]string{"true": "false", "POINT": "COUNT", "credit-ord": "other", ":10": ":1"}[wrong], 1)
		_, err = query()
		require.Error(t, err)
	}
	consumed = receipt
	lost = true
	_, err = query()
	require.Error(t, err)
	n := calls
	granted = false
	restarted, err := NewOPCPay(map[string]string{"projectId": "proj"})
	require.NoError(t, err)
	restarted.client.Transport = p.client.Transport
	p = restarted
	for i := 0; i < 2; i++ {
		got, err := query()
		require.NoError(t, err)
		require.Equal(t, payment.ProviderStatusPaid, got.Status)
		require.Equal(t, 10.0, got.Amount)
		require.Equal(t, "txn", got.TradeNo)
	}
	require.Equal(t, n, calls)
}
