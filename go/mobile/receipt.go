package mobile

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
)

const maxEncodedReceiptBytes = 4 * 1024 * 1024

// mobileReceipt handles only the configured Brave Origin Android receipt
// shape. The receipt and purchase token are never logged.
func (e *Engine) mobileReceipt(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxEncodedReceiptBytes+1))
	if err != nil || len(body) == 0 || len(body) > maxEncodedReceiptBytes {
		http.Error(w, "invalid receipt", http.StatusBadRequest)
		return
	}
	decoded, err := base64.StdEncoding.Strict().DecodeString(strings.TrimSpace(string(body)))
	if err != nil {
		http.Error(w, "invalid receipt", http.StatusBadRequest)
		return
	}
	var receipt struct {
		Type           string `json:"type"`
		Package        string `json:"package"`
		SubscriptionID string `json:"subscription_id"`
		RawReceipt     string `json:"raw_receipt"`
	}
	decoder := json.NewDecoder(strings.NewReader(string(decoded)))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&receipt); err != nil {
		http.Error(w, "invalid receipt", http.StatusBadRequest)
		return
	}
	var extra any
	if err = decoder.Decode(&extra); err != io.EOF {
		http.Error(w, "invalid receipt", http.StatusBadRequest)
		return
	}
	if strings.TrimSpace(receipt.RawReceipt) == "" {
		http.Error(w, "receipt is not for configured Brave Origin", http.StatusForbidden)
		return
	}
	if receipt.Type != "android" || receipt.Package != "com.brave.browser" || receipt.SubscriptionID != "brave.origin.perpetual" {
		http.Error(w, "receipt is not for configured Brave Origin", http.StatusForbidden)
		return
	}
	e.logf("served synthetic POST Android Origin receipt")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]string{"orderId": e.orderID})
}
