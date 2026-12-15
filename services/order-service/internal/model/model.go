package model

import "time"

type Order struct {
	ID              int64       `json:"id"`
	UserID          int64       `json:"user_id"`
	Status          string      `json:"status"`
	TotalPrice      float64     `json:"total_price"`
	DeliveryAddress string      `json:"delivery_address"`
	DeliveryMethod  string      `json:"delivery_method"`
	Comment         string      `json:"comment"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	Items           []OrderItem `json:"items,omitempty"`
}

type OrderItem struct {
	ID        int64   `json:"id"`
	OrderID   int64   `json:"order_id"`
	ProductID int64   `json:"product_id"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unit_price"`
	LineTotal float64 `json:"line_total"`
}

type CreateOrderRequest struct {
	DeliveryAddress string `json:"delivery_address"`
	DeliveryMethod  string `json:"delivery_method"`
	Comment         string `json:"comment"`
}

// Delivery methods supported by the shop.
const (
	DeliveryCourier = "courier"
	DeliveryPickup  = "pickup"
	DeliveryExpress = "express"
)

// IsValidDeliveryMethod reports whether the delivery method is supported.
func IsValidDeliveryMethod(m string) bool {
	switch m {
	case DeliveryCourier, DeliveryPickup, DeliveryExpress:
		return true
	default:
		return false
	}
}

type UpdateStatusRequest struct {
	Status string `json:"status"`
}

type ListOrdersResponse struct {
	Items []Order `json:"items"`
	Total int     `json:"total"`
	Page  int     `json:"page"`
	Limit int     `json:"limit"`
}

// Cart response from cart-service
type CartResponse struct {
	Items []CartItem `json:"items"`
	Total float64    `json:"total"`
}

type CartItem struct {
	ID        int64   `json:"id"`
	UserID    int64   `json:"user_id"`
	ProductID int64   `json:"product_id"`
	Quantity  int     `json:"quantity"`
	Price     float64 `json:"price"`
}

// ProductInfo is the catalog-service response (used when validating order items).
type ProductInfo struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Price    float64 `json:"price"`
	IsActive bool    `json:"is_active"`
	StockQty int     `json:"stock_qty"`
}