// Package mobile is the shared proxy core used by the Android and Windows
// builds of TuiBrave. It serves an HTTP forward proxy and a SOCKS5 proxy on
// loopback; the Android build additionally attaches the VPN interface to the
// SOCKS5 listener (see tunnel.go).
package mobile

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
)

const itemID = "local-origin-item"

var safeID = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)

// Engine owns the loopback proxies and the generated certificates.
type Engine struct {
	orderID     string
	mobileWeb   bool
	offline     bool
	cert        *tls.Certificate
	caPEM       []byte
	caDER       []byte
	fingerprint string
	webAddr     string
	socksAddr   string
	webLn       net.Listener
	socksLn     net.Listener
	webSrv      *http.Server
	transport   *http.Transport
	log         *ringLog
	mu          sync.Mutex
	conns       map[net.Conn]struct{}
	closed      bool
	wg          sync.WaitGroup
}

// Start loads the local CA, starts the HTTP and SOCKS5 proxies on random
// loopback ports, and returns the running engine.
func Start(dataDir, orderID string, mobileWeb, offline bool) (*Engine, error) {
	if !safeID.MatchString(orderID) {
		return nil, errors.New("order ID is required and may contain only letters, digits, . _ ~ -")
	}
	set, err := ensureCertificates(dataDir)
	if err != nil {
		return nil, err
	}
	e := &Engine{
		orderID:     orderID,
		mobileWeb:   mobileWeb,
		offline:     offline,
		cert:        &set.cert,
		caPEM:       set.caPEM,
		caDER:       set.caDER,
		fingerprint: set.fingerprint,
		log:         newRingLog(),
		conns:       make(map[net.Conn]struct{}),
	}
	e.transport = &http.Transport{
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:     true,
		TLSHandshakeTimeout:   15 * time.Second,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
		ExpectContinueTimeout: 1 * time.Second,
	}
	e.socksLn, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	e.webLn, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		_ = e.socksLn.Close()
		return nil, err
	}
	e.socksAddr = e.socksLn.Addr().String()
	e.webAddr = e.webLn.Addr().String()
	e.webSrv = &http.Server{Handler: e, ReadHeaderTimeout: 15 * time.Second}

	e.wg.Add(2)
	go func() {
		defer e.wg.Done()
		e.serveSOCKS(e.socksLn)
	}()
	go func() {
		defer e.wg.Done()
		_ = e.webSrv.Serve(e.webLn)
	}()

	e.logf("HTTP proxy listening on %s", e.webAddr)
	e.logf("SOCKS5 proxy listening on %s", e.socksAddr)
	e.logf("CA SHA-256 %s", e.fingerprint)
	return e, nil
}

// Stop closes listeners and active connections.
func (e *Engine) Stop() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	conns := make([]net.Conn, 0, len(e.conns))
	for c := range e.conns {
		conns = append(conns, c)
	}
	e.mu.Unlock()

	if e.socksLn != nil {
		_ = e.socksLn.Close()
	}
	if e.webSrv != nil {
		_ = e.webSrv.Close()
	}
	for _, c := range conns {
		_ = c.Close()
	}
	e.transport.CloseIdleConnections()
	e.wg.Wait()
	e.logf("proxy stopped")
}

// SocksAddress is the loopback SOCKS5 endpoint used by the VPN tunnel.
func (e *Engine) SocksAddress() string { return e.socksAddr }

// WebProxyAddress is the loopback HTTP proxy endpoint.
func (e *Engine) WebProxyAddress() string { return e.webAddr }

// OrderID is the purchase ID served locally.
func (e *Engine) OrderID() string { return e.orderID }

// CertificatePEM returns the local CA in PEM form.
func (e *Engine) CertificatePEM() []byte { return e.caPEM }

// CertificateDER returns the local CA in DER form.
func (e *Engine) CertificateDER() []byte { return e.caDER }

// CertificateFingerprint returns the SHA-256 fingerprint of the local CA.
func (e *Engine) CertificateFingerprint() string { return e.fingerprint }

// Logs returns recent proxy log lines.
func (e *Engine) Logs() string { return e.log.String() }

func (e *Engine) logf(format string, args ...any) {
	e.log.addf(format, args...)
}

func (e *Engine) shouldIntercept(host string) bool {
	if strings.EqualFold(host, paymentHost) {
		return true
	}
	return e.mobileWeb && strings.EqualFold(host, accountHost)
}

func (e *Engine) track(c net.Conn) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return false
	}
	e.conns[c] = struct{}{}
	return true
}

func (e *Engine) untrack(c net.Conn) {
	e.mu.Lock()
	delete(e.conns, c)
	e.mu.Unlock()
}
