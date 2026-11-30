package mobile

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ServeHTTP implements the HTTP forward proxy.
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		e.handleConnect(w, r)
		return
	}
	if r.URL.Scheme == "" && r.URL.Host == "" && r.URL.Path == "/ca.crt" && r.URL.RawQuery == "" {
		e.serveCA(w, r)
		return
	}
	if r.URL.Scheme == "" || r.URL.Host == "" {
		http.Error(w, "absolute proxy URL required", http.StatusBadRequest)
		return
	}
	e.serveRequest(w, r)
}

func (e *Engine) serveRequest(w http.ResponseWriter, r *http.Request) {
	if e.mobileWeb && strings.EqualFold(r.URL.Hostname(), accountHost) &&
		r.Method == http.MethodGet && r.URL.Path == "/" &&
		r.URL.Query().Get("intent") == "recover" && r.URL.Query().Get("product") == "origin" {
		e.serveMobileRestore(w)
		return
	}
	if strings.EqualFold(r.URL.Hostname(), paymentHost) && r.URL.Path == "/v1/orders/receipt" {
		e.mobileReceipt(w, r)
		return
	}
	if strings.EqualFold(r.URL.Hostname(), paymentHost) && e.synthetic(w, r) {
		return
	}
	if e.offline {
		e.logf("offline: refused %s %s", r.Method, r.URL.Redacted())
		http.Error(w, "upstream disabled", http.StatusBadGateway)
		return
	}
	if r.URL.Scheme != "http" && r.URL.Scheme != "https" {
		http.Error(w, "unsupported URL scheme", http.StatusBadRequest)
		return
	}
	upstream := &httputil.ReverseProxy{
		Director: func(req *http.Request) {
			// Do not leak the device address upstream.
			req.Header["X-Forwarded-For"] = nil
		},
		Transport: e.transport,
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			e.logf("upstream error: %v", err)
			http.Error(w, "upstream request failed", http.StatusBadGateway)
		},
	}
	upstream.ServeHTTP(w, r)
}

func (e *Engine) synthetic(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "v1" || parts[1] != "orders" || parts[2] != e.orderID {
		return false
	}
	if len(parts) == 3 {
		e.logf("served synthetic GET order")
		now := time.Now().UTC()
		stamp := now.Format(time.RFC3339)
		expires := now.AddDate(10, 0, 0).Format(time.RFC3339)
		item := map[string]any{
			"id": itemID, "orderId": e.orderID, "sku": "brave-origin-premium-perpetual-license", "createdAt": stamp, "updatedAt": stamp,
			"currency": "USD", "quantity": 1, "price": "1.00", "subtotal": "1.00",
			"location": "origin.brave.com", "description": "Brave Origin", "credentialType": "time-limited",
		}
		writeJSON(w, map[string]any{
			"id": e.orderID, "createdAt": stamp, "updatedAt": stamp, "currency": "USD", "totalPrice": "1.00",
			"location": "origin.brave.com", "merchantId": "brave-origin", "status": "paid", "items": []any{item},
			"metadata": map[string]any{}, "expiresAt": expires, "lastPaidAt": stamp,
		})
		return true
	}
	if len(parts) == 8 && parts[3] == "credentials" && parts[4] == "items" && parts[5] == itemID && parts[6] == "batches" && safeID.MatchString(parts[7]) {
		e.logf("served synthetic GET time-limited credential")
		now := time.Now().UTC()
		writeJSON(w, []any{map[string]any{
			"id": itemID, "orderId": e.orderID, "issuedAt": now.AddDate(0, 0, -1).Format("2006-01-02"),
			"expiresAt": now.AddDate(10, 0, 0).Format("2006-01-02"), "token": "local-origin-token",
		}})
		return true
	}
	return false
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

func (e *Engine) serveCA(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="brave-origin-local-ca.crt"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(e.caPEM)))
	if r.Method == http.MethodGet {
		_, _ = w.Write(e.caPEM)
	}
}

func (e *Engine) handleConnect(w http.ResponseWriter, r *http.Request) {
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host == "" || port == "" {
		http.Error(w, "invalid CONNECT target", http.StatusBadRequest)
		return
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "CONNECT unsupported", http.StatusInternalServerError)
		return
	}
	if port == "443" && e.shouldIntercept(host) {
		conn, rw, err := hijacker.Hijack()
		if err != nil {
			return
		}
		if _, err = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err == nil {
			err = rw.Flush()
		}
		if err != nil {
			_ = conn.Close()
			return
		}
		e.logf("intercepting %s (HTTP CONNECT)", strings.ToLower(host))
		e.serveInterceptedTLS(&bufferedConn{Conn: conn, reader: rw.Reader}, strings.ToLower(host))
		return
	}
	if e.offline {
		e.logf("offline: refused CONNECT %s", r.Host)
		http.Error(w, "upstream disabled", http.StatusBadGateway)
		return
	}
	upstream, err := net.DialTimeout("tcp", r.Host, 15*time.Second)
	if err != nil {
		http.Error(w, "CONNECT upstream failed", http.StatusBadGateway)
		return
	}
	if !e.track(upstream) {
		_ = upstream.Close()
		return
	}
	defer e.untrack(upstream)

	client, rw, err := hijacker.Hijack()
	if err != nil {
		_ = upstream.Close()
		return
	}
	if _, err = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err == nil {
		err = rw.Flush()
	}
	if err != nil {
		_ = client.Close()
		_ = upstream.Close()
		return
	}
	relay(&bufferedConn{Conn: client, reader: rw.Reader}, upstream)
}

func (e *Engine) serveInterceptedTLS(conn net.Conn, host string) {
	tlsConn := tls.Server(conn, &tls.Config{
		Certificates: []tls.Certificate{*e.cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	})
	defer tlsConn.Close()
	_ = tlsConn.SetDeadline(time.Now().Add(15 * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		e.logf("TLS handshake for %s failed: %v", host, err)
		return
	}
	_ = tlsConn.SetDeadline(time.Time{})

	listener := newOneConnListener(tlsConn)
	server := &http.Server{ReadHeaderTimeout: 15 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		req.URL.Scheme = "https"
		req.URL.Host = net.JoinHostPort(host, "443")
		e.serveRequest(w, req)
	})}
	_ = server.Serve(listener)
}

func relay(client, upstream net.Conn) {
	defer client.Close()
	defer upstream.Close()
	finished := make(chan struct{}, 1)
	go func() {
		_, _ = io.Copy(upstream, client)
		if c, ok := upstream.(interface{ CloseWrite() error }); ok {
			_ = c.CloseWrite()
		}
		finished <- struct{}{}
	}()
	_, _ = io.Copy(client, upstream)
	_ = client.Close()
	_ = upstream.Close()
	<-finished
}

type bufferedConn struct {
	net.Conn
	reader *bufio.Reader
}

func (c *bufferedConn) Read(b []byte) (int, error) { return c.reader.Read(b) }

// oneConnListener serves a single hijacked connection and blocks Accept until
// that connection closes.
type oneConnListener struct {
	conn  net.Conn
	once  sync.Once
	done  chan struct{}
	taken bool
	mu    sync.Mutex
}

type notifyingConn struct {
	net.Conn
	done func()
}

func (c *notifyingConn) Close() error {
	err := c.Conn.Close()
	c.done()
	return err
}

func newOneConnListener(c net.Conn) *oneConnListener {
	return &oneConnListener{conn: c, done: make(chan struct{})}
}

func (l *oneConnListener) Accept() (net.Conn, error) {
	l.mu.Lock()
	if !l.taken {
		l.taken = true
		l.mu.Unlock()
		return &notifyingConn{Conn: l.conn, done: func() { l.once.Do(func() { close(l.done) }) }}, nil
	}
	l.mu.Unlock()
	<-l.done
	return nil, net.ErrClosed
}

func (l *oneConnListener) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.conn.Close()
}

func (l *oneConnListener) Addr() net.Addr { return l.conn.LocalAddr() }
