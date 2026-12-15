package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type webhookReq struct {
	TransactionID string  `json:"transaction_id"`
	OrderID       int64   `json:"order_id"`
	Status        string  `json:"status"`
	Amount        float64 `json:"amount"`
	Signature     string  `json:"signature"`
}

func webhookPayload(r webhookReq) string {
	return fmt.Sprintf("%s|%d|%.2f|%s", r.TransactionID, r.OrderID, r.Amount, r.Status)
}

func signHMAC(secret []byte, payload string) string {
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

// paymentWebhookHandler verifies the webhook HMAC signature at the gateway and proxies the request to payment-service.
// A bad signature yields 401 (defense-in-depth; payment-service also verifies the signature).
func paymentWebhookHandler(proxy http.Handler, secret []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, `{"error":{"code":"BAD_REQUEST","message":"cannot read body"}}`)
			return
		}
		var req webhookReq
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, http.StatusBadRequest, `{"error":{"code":"BAD_REQUEST","message":"invalid JSON body"}}`)
			return
		}
		if req.Signature == "" {
			writeJSON(w, http.StatusUnauthorized, `{"error":{"code":"INVALID_SIGNATURE","message":"missing signature"}}`)
			return
		}
		expected := signHMAC(secret, webhookPayload(req))
		if !hmac.Equal([]byte(strings.ToLower(req.Signature)), []byte(expected)) {
			writeJSON(w, http.StatusUnauthorized, `{"error":{"code":"INVALID_SIGNATURE","message":"invalid webhook signature"}}`)
			return
		}
		r.Body = io.NopCloser(strings.NewReader(string(body)))
		r.ContentLength = int64(len(body))
		proxy.ServeHTTP(w, r)
	}
}

// demoSignHandler is a demo-only helper endpoint: it computes the webhook HMAC signature
// so the browser shell can imitate the payment provider (in reality the provider issues the signature).
func demoSignHandler(secret []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req webhookReq
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, `{"error":{"code":"BAD_REQUEST","message":"invalid JSON body"}}`)
			return
		}
		payload := webhookPayload(req)
		writeJSON(w, http.StatusOK, fmt.Sprintf(`{"payload":%q,"signature":%q}`, payload, signHMAC(secret, payload)))
	}
}