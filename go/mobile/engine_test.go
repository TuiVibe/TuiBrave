package mobile

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func proxyClient(t *testing.T, e *Engine) *http.Client {
	t.Helper()
	proxyURL, err := url.Parse("http://" + e.WebProxyAddress())
	if err != nil {
		t.Fatalf("parse proxy URL: %v", err)
	}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)},
	}
}

func TestSyntheticOrderThroughHTTPProxy(t *testing.T) {
	e, err := Start(t.TempDir(), "restore-123", true, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer e.Stop()

	resp, err := proxyClient(t, e).Get("http://" + paymentHost + "/v1/orders/restore-123")
	if err != nil {
		t.Fatalf("GET order: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var order struct {
		ID     string `json:"id"`
		Status string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&order); err != nil {
		t.Fatalf("decode order: %v", err)
	}
	if order.ID != "restore-123" || order.Status != "paid" {
		t.Fatalf("order = %+v, want synthetic paid order", order)
	}
}

func TestAndroidReceiptIsAccepted(t *testing.T) {
	e, err := Start(t.TempDir(), "restore-123", true, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer e.Stop()

	receipt := base64.StdEncoding.EncodeToString([]byte(`{"type":"android","package":"com.brave.browser","subscription_id":"brave.origin.perpetual","raw_receipt":"purchase-token"}`))
	resp, err := proxyClient(t, e).Post("http://"+paymentHost+"/v1/orders/receipt", "application/json", strings.NewReader(receipt))
	if err != nil {
		t.Fatalf("POST receipt: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	var body map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode receipt response: %v", err)
	}
	if body["orderId"] != "restore-123" {
		t.Fatalf("orderId = %q, want restore-123", body["orderId"])
	}
}

func TestForeignReceiptIsRejected(t *testing.T) {
	e, err := Start(t.TempDir(), "restore-123", true, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer e.Stop()

	receipt := base64.StdEncoding.EncodeToString([]byte(`{"type":"android","package":"com.example.app","subscription_id":"brave.origin.perpetual","raw_receipt":"purchase-token"}`))
	resp, err := proxyClient(t, e).Post("http://"+paymentHost+"/v1/orders/receipt", "application/json", strings.NewReader(receipt))
	if err != nil {
		t.Fatalf("POST receipt: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestCertificateIsStable(t *testing.T) {
	dir := t.TempDir()
	first, err := CertificateDER(dir)
	if err != nil {
		t.Fatalf("CertificateDER: %v", err)
	}
	second, err := CertificateDER(dir)
	if err != nil {
		t.Fatalf("CertificateDER again: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("CA certificate changed between calls")
	}
	fingerprint, err := CertificateFingerprint(dir)
	if err != nil || fingerprint == "" {
		t.Fatalf("CertificateFingerprint = %q, %v", fingerprint, err)
	}
}
