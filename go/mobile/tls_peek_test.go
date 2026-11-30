package mobile

import (
	"bufio"
	"crypto/tls"
	"net"
	"testing"
)

func TestPeekClientHelloSNI(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		client := tls.Client(clientConn, &tls.Config{ServerName: paymentHost, InsecureSkipVerify: true})
		_ = client.Handshake()
	}()

	sni, err := peekClientHello(bufio.NewReaderSize(serverConn, 32*1024))
	if err != nil {
		t.Fatalf("peekClientHello: %v", err)
	}
	if sni != paymentHost {
		t.Fatalf("SNI = %q, want %q", sni, paymentHost)
	}
}

func TestPeekClientHelloRejectsPlainHTTP(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	go func() {
		_, _ = clientConn.Write([]byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n"))
	}()

	if _, err := peekClientHello(bufio.NewReaderSize(serverConn, 32*1024)); err != errNotTLS {
		t.Fatalf("error = %v, want errNotTLS", err)
	}
}
