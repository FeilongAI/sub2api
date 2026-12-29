package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/payment/provider"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

func (s *PaymentService) OPCCheckout(ctx context.Context, uid int64) (*provider.OPCCheckout, error) {
	ctx, cancel := context.WithTimeout(ctx, 22*time.Second)
	defer cancel()
	inst, err := s.configService.resolveEnabledVisibleMethodInstance(ctx, payment.TypeOPCPay)
	if err != nil || inst == nil || inst.ProviderKey != payment.TypeOPCPay {
		return nil, fmt.Errorf("opcpay unavailable")
	}
	cfg, err := s.configService.decryptConfig(inst.Config)
	if err != nil {
		return nil, err
	}
	p, err := provider.NewOPCPay(cfg)
	if err != nil {
		return nil, err
	}
	return p.Checkout(ctx, uid)
}

func (s *PaymentService) prepareOPC(ctx context.Context, r *CreateOrderRequest) (*CreateOrderResponse, error) {
	if r.OrderType != payment.OrderTypeBalance || r.UserID <= 0 || len(r.OPCAction) < 16 || len(r.OPCAction) > 64 || r.OPCSKU == "" {
		return nil, infraerrors.BadRequest("INVALID_INPUT", "invalid recharge request")
	}
	hash := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", r.UserID, r.OPCAction)))
	r.opcOrder = fmt.Sprintf("opc_%x", hash[:16])
	o, err := s.entClient.PaymentOrder.Query().Where(paymentorder.OutTradeNoEQ(r.opcOrder)).Only(ctx)
	if err == nil {
		return s.resumeOPC(ctx, o, *r)
	}
	if !dbent.IsNotFound(err) {
		return nil, err
	}
	c, err := s.OPCCheckout(ctx, r.UserID)
	if err != nil {
		return nil, infraerrors.ServiceUnavailable("OPCPAY_UNAVAILABLE", "OPCPay unavailable")
	}
	for _, opt := range c.Options {
		if opt.SKU != r.OPCSKU {
			continue
		}
		price, err := strconv.ParseFloat(opt.Price, 64)
		if err != nil || price != r.Amount || opt.Version != r.OPCVersion {
			break
		}
		r.Amount = price
		r.opcOption = opt
		r.opcProject = c.Project
		return nil, nil
	}
	return nil, infraerrors.BadRequest("OPCPAY_PRICE_UNAVAILABLE", "refresh packages")
}

func (s *PaymentService) resumeOPC(ctx context.Context, o *dbent.PaymentOrder, r CreateOrderRequest) (*CreateOrderResponse, error) {
	if o.UserID != r.UserID || o.PaymentType != payment.TypeOPCPay || o.ProviderSnapshot["sku"] != r.OPCSKU || o.PayAmount != r.Amount || o.Status != OrderStatusPending || !o.ExpiresAt.After(time.Now()) {
		return nil, infraerrors.BadRequest("OPCPAY_ORDER_CLOSED", "check previous order before starting a new payment")
	}
	pr := &payment.CreatePaymentResponse{Currency: "CNY", PayURL: psStringValue(o.PayURL), QRCode: psStringValue(o.QrCode)}
	if pr.PayURL == "" {
		p, err := s.getOrderProvider(ctx, o)
		if err != nil {
			return nil, err
		}
		if p.ProviderKey() != payment.TypeOPCPay {
			return nil, fmt.Errorf("unexpected provider")
		}
		pr, err = p.CreatePayment(ctx, payment.CreatePaymentRequest{PaymentType: r.PaymentType, UserID: o.UserID, OrderID: o.OutTradeNo, Amount: fmt.Sprintf("%.2f", o.PayAmount), QueryReference: paymentOrderQueryReference(o, p)})
		if err != nil {
			return nil, err
		}
		if _, err = s.entClient.PaymentOrder.UpdateOneID(o.ID).Where(paymentorder.StatusEQ(OrderStatusPending)).SetPayURL(pr.PayURL).SetQrCode(pr.QRCode).Save(ctx); err != nil {
			return nil, err
		}
	}
	return buildCreateOrderResponse(o, r, o.PayAmount, &payment.InstanceSelection{ProviderKey: payment.TypeOPCPay}, pr, payment.CreatePaymentResultOrderCreated), nil
}
