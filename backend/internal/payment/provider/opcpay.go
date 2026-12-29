package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// OPCPay sells fixed-price QUANTITY packages. A transaction status alone
// does not grant credit: the purchased entitlement must also be consumed.
type OPCPay struct {
	key     string
	project string
	client  *http.Client
}

func NewOPCPay(config map[string]string) (*OPCPay, error) {
	key, project := strings.TrimSpace(os.Getenv("opcpay_api_key")), strings.TrimSpace(config["projectId"])
	if key == "" || project == "" {
		return nil, errors.New("opcpay requires server configuration and projectId")
	}
	return &OPCPay{key: key, project: project, client: &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

func (*OPCPay) Name() string             { return "OPCPay" }
func (*OPCPay) ProviderKey() string      { return payment.TypeOPCPay }
func (*OPCPay) SupportedTypes() []string { return []string{payment.TypeOPCPay} }
func (*OPCPay) VerifyNotification(context.Context, string, map[string]string) (*payment.PaymentNotification, error) {
	return nil, errors.New("opcpay has no payment notification endpoint")
}
func (*OPCPay) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	return nil, errors.New("opcpay refunds are not supported")
}

func (p *OPCPay) call(ctx context.Context, path string, input, output any) error {
	method := http.MethodGet
	var body io.Reader
	if input != nil {
		data, err := json.Marshal(input)
		if err != nil {
			return err
		}
		method = http.MethodPost
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://ai6666.com/opcpay/api/pay/v1"+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.client.Do(req)
	if err != nil {
		return fmt.Errorf("opcpay %s: transport failed", path)
	}
	defer resp.Body.Close()
	if path == "/consumption" && resp.StatusCode == 404 {
		var e struct {
			Code string `json:"error_code"`
		}
		if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&e) == nil && e.Code == "NOT_FOUND" {
			return errNoReceipt
		}
	}
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("opcpay %s: HTTP %d", path, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil || json.Unmarshal(data, output) != nil {
		return fmt.Errorf("opcpay %s: invalid response", path)
	}
	return nil
}

type OPCOption struct {
	Name     string `json:"display_name"`
	Version  int64  `json:"price_version"`
	SKU      string `json:"sku_id"`
	Price    string `json:"price"`
	Currency string `json:"currency"`
	Mode     string `json:"billing_mode"`
	Unit     string `json:"quota_unit"`
	Quantity int64  `json:"quota_amount"`
}

// Persist the exact quote with the order. The transaction API does not
// report a price and the merchant can change the catalog after checkout.
type opcQuote struct {
	User        string
	Order       string
	Project     string
	Key, Reason string
	Option      OPCOption
}

var opcPrice = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})(\.[0-9]{1,2})?$`)

func (o OPCOption) valid() bool {
	return o.SKU != "" && o.Currency == "CNY" && o.Mode == "QUANTITY" && (o.Unit == "COUNT" || o.Unit == "POINT") && o.Quantity > 0 && opcPrice.MatchString(o.Price) && opcMoney(o.Price) != "0.00"
}
func opcMoney(price string) string {
	whole, fraction, _ := strings.Cut(price, ".")
	return whole + "." + (fraction + "00")[:2]
}

var errNoReceipt = errors.New("opcpay consumption not found")

type OPCAccess struct {
	Granted   bool   `json:"access_granted"`
	Requires  bool   `json:"requires_consumption"`
	Decision  string `json:"decision"`
	Unit      string `json:"quota_unit"`
	Remaining *int64 `json:"remaining"`
}
type OPCCheckout struct {
	Options []OPCOption `json:"charging_options"`
	Access  OPCAccess   `json:"access"`
	Project string      `json:"-"`
}

func (p *OPCPay) capabilities(ctx context.Context, purchase bool) error {
	var caps struct {
		Configured bool            `json:"provider_configured"`
		Flags      map[string]bool `json:"capabilities"`
	}
	if err := p.call(ctx, "/capabilities", nil, &caps); err != nil {
		return err
	}
	if !caps.Configured || !caps.Flags["transaction_query"] || !caps.Flags["entitlement_query"] || !caps.Flags["consumption"] || (purchase && !caps.Flags["purchase_entry"]) {
		return errors.New("opcpay capabilities unavailable")
	}
	return nil
}
func (p *OPCPay) access(ctx context.Context, user string, amount int64) (OPCAccess, error) {
	var a OPCAccess
	err := p.call(ctx, "/access", map[string]any{"user_id": user, "amount": amount}, &a)
	return a, err
}
func (p *OPCPay) Checkout(ctx context.Context, uid int64) (*OPCCheckout, error) {
	if uid <= 0 {
		return nil, errors.New("invalid user")
	}
	if err := p.capabilities(ctx, true); err != nil {
		return nil, err
	}
	var product struct {
		Status  string      `json:"capability_status"`
		Mode    string      `json:"billing_mode"`
		Unit    string      `json:"quota_unit"`
		Options []OPCOption `json:"charging_options"`
	}
	// Both reads require the capability check above but are independent.
	var a OPCAccess
	group, readCtx := errgroup.WithContext(ctx)
	group.Go(func() error { return p.call(readCtx, "/product", nil, &product) })
	group.Go(func() error {
		var err error
		a, err = p.access(readCtx, strconv.FormatInt(uid, 10), 1)
		return err
	})
	if err := group.Wait(); err != nil {
		return nil, err
	}
	if product.Status != "ENABLED" || product.Mode != "QUANTITY" {
		return nil, errors.New("unsupported opcpay product")
	}
	c := &OPCCheckout{Project: p.project}
	seen := map[string]bool{}
	for _, o := range product.Options {
		if !o.valid() || (product.Unit != "" && product.Unit != o.Unit) {
			continue
		}
		if seen[o.SKU] {
			return nil, errors.New("duplicate sku")
		}
		seen[o.SKU] = true
		c.Options = append(c.Options, o)
	}
	if len(c.Options) == 0 {
		return nil, errors.New("no usable packages")
	}
	// Quantity responses may omit decision when reporting a numeric balance.
	needsPurchase := !a.Granted && (a.Decision == "PURCHASE_REQUIRED" || (a.Decision == "" && a.Remaining != nil && *a.Remaining == 0 && a.Unit == product.Unit))
	if !needsPurchase && !(a.Granted && (a.Decision == "" || a.Decision == "ALLOW")) {
		return nil, errors.New("opcpay access unavailable")
	}
	c.Access = a
	return c, nil
}
func (o OPCOption) Reference(uid int64, order, project string) string {
	data, _ := json.Marshal(opcQuote{User: strconv.FormatInt(uid, 10), Order: order, Project: project, Option: o, Key: "credit-" + order, Reason: "API balance recharge"})
	return string(data)
}
func (p *OPCPay) CreatePayment(ctx context.Context, r payment.CreatePaymentRequest) (*payment.CreatePaymentResponse, error) {
	var q opcQuote
	if json.Unmarshal([]byte(r.QueryReference), &q) != nil || r.UserID <= 0 || q.User != strconv.FormatInt(r.UserID, 10) || q.Project != p.project || r.OrderID == "" || q.Order != r.OrderID || r.PaymentType != payment.TypeOPCPay || !q.Option.valid() || !opcPrice.MatchString(r.Amount) || opcMoney(q.Option.Price) != opcMoney(r.Amount) {
		return nil, infraerrors.BadRequest("OPCPAY_PRICE_UNAVAILABLE", "invalid OPCPay order")
	}
	if err := p.capabilities(ctx, true); err != nil {
		return nil, err
	}
	selected := q.Option
	var purchase struct {
		Status string    `json:"status"`
		Key    string    `json:"idempotency_key"`
		URL    string    `json:"purchase_url"`
		Option OPCOption `json:"charging_option"`
	}
	if err := p.call(ctx, "/purchase", map[string]string{"user_id": q.User, "idempotency_key": q.Order, "sku_id": selected.SKU}, &purchase); err != nil {
		return nil, err
	}
	u, err := url.Parse(purchase.URL)
	if err != nil || u.Scheme != "alipays" || u.Host != "platformapi" || u.User != nil || u.Path != "/startapp" || u.Query().Get("appId") != "2021006180624128" || !strings.HasPrefix(u.Query().Get("page"), "pages/order/index?purchaseLinkId=") || purchase.Status != "READY" || purchase.Key != q.Order || purchase.Option != selected {
		return nil, errors.New("invalid opcpay purchase confirmation")
	}
	return &payment.CreatePaymentResponse{PayURL: purchase.URL, QRCode: purchase.URL, Currency: "CNY"}, nil
}

func (p *OPCPay) QueryOrder(ctx context.Context, ref string) (*payment.QueryOrderResponse, error) {
	var q opcQuote
	if json.Unmarshal([]byte(ref), &q) != nil || q.Project != p.project || q.Order == "" || q.User == "" || !q.Option.valid() {
		return nil, errors.New("missing or invalid opcpay quote")
	}
	if q.Key != "credit-"+q.Order || q.Reason == "" {
		return nil, errors.New("invalid consumption intent")
	}
	if err := p.capabilities(ctx, false); err != nil {
		return nil, err
	}
	var tx struct {
		Project string `json:"project_id"`
		User    string `json:"user_id"`
		Key     string `json:"idempotency_key"`
		Status  string `json:"status"`
		Trade   string `json:"trade_no"`
		Checked string `json:"checked_at"`
	}
	if err := p.call(ctx, "/transactions/query", map[string]string{"user_id": q.User, "idempotency_key": q.Order}, &tx); err != nil {
		return nil, err
	}
	if tx.Project != p.project || tx.User != q.User || tx.Key != q.Order {
		return nil, errors.New("opcpay transaction identity mismatch")
	}
	switch tx.Status {
	case "PENDING", "UNKNOWN":
		return &payment.QueryOrderResponse{Status: payment.ProviderStatusPending, Metadata: map[string]string{"checked_at": tx.Checked}}, nil
	case "REFUNDED":
		return &payment.QueryOrderResponse{Status: payment.ProviderStatusRefunded}, nil
	case "PAID":
		if tx.Trade == "" || tx.Checked == "" {
			return nil, errors.New("missing opcpay transaction evidence")
		}
	default:
		return nil, errors.New("opcpay transaction not confirmed")
	}
	amount, err := strconv.ParseFloat(q.Option.Price, 64)
	if err != nil || amount <= 0 {
		return nil, errors.New("invalid opcpay price")
	}
	// A retry after a timeout or crash must reuse the same consumption key.
	key := q.Key
	var receipt struct {
		Status    string `json:"status"`
		Confirmed bool   `json:"confirmed"`
		Key       string `json:"idempotency_key"`
		Unit      string `json:"quota_unit"`
		Consumed  int64  `json:"consumed"`
	}
	err = p.call(ctx, "/consumption", map[string]string{"user_id": q.User, "idempotency_key": key}, &receipt)
	if errors.Is(err, errNoReceipt) {
		access, e := p.access(ctx, q.User, q.Option.Quantity)
		if e != nil {
			return nil, e
		}
		if !access.Granted || !access.Requires || (access.Decision != "" && access.Decision != "ALLOW") || access.Unit != q.Option.Unit || access.Remaining == nil || *access.Remaining < q.Option.Quantity {
			return nil, errors.New("opcpay quota pending")
		}
		err = p.call(ctx, "/consume", map[string]any{"user_id": q.User, "idempotency_key": key, "amount": q.Option.Quantity, "reason": q.Reason}, &receipt)
	}
	if err != nil {
		return nil, err
	}
	if receipt.Status != "SUCCEEDED" || !receipt.Confirmed || receipt.Key != key || receipt.Consumed != q.Option.Quantity || receipt.Unit != q.Option.Unit {
		return nil, errors.New("opcpay consumption unconfirmed")
	}
	return &payment.QueryOrderResponse{Status: payment.ProviderStatusPaid, TradeNo: tx.Trade, Amount: amount, Metadata: map[string]string{"checked_at": tx.Checked, "consumption_key": q.Key}}, nil
}
