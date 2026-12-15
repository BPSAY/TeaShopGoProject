package model

import "time"

type Payment struct {
	ID            int64      `json:"id"`
	OrderID       int64      `json:"order_id"`
	Amount        float64    `json:"amount"`
	Method        string     `json:"method"`
	Status        string     `json:"status"`
	TransactionID string     `json:"transaction_id,omitempty"`
	PaidAt        *time.Time `json:"paid_at,omitempty"`
	PaymentURL    string     `json:"payment_url,omitempty"` // returned on creation
}

type CreatePaymentRequest struct {
	OrderID int64  `json:"order_id"`
	Method  string `json:"method"` // card, sbp, cash_on_delivery
}

type WebhookRequest struct {
	TransactionID string  `json:"transaction_id"`
	OrderID       int64   `json:"order_id"`
	Status        string  `json:"status"` // paid, failed
	Amount        float64 `json:"amount"`
	Signature     string  `json:"signature"` // for demo; in prod verify HMAC
}

type OrderInfo struct {
	ID         int64   `json:"id"`
	UserID     int64   `json:"user_id"`
	Status     string  `json:"status"`
	TotalPrice float64 `json:"total_price"`
}
