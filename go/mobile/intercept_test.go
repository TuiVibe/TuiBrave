package mobile

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/http"
	"testing"
)

func TestInterceptedTLS(t *testing.T) {
	e, err := Start(t.TempDir(), "restore-123", true, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer e.Stop()

	serverConn, clientConn := net.Pipe()
	go e.serveInterceptedTLS(serverConn, paymentHost)

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(e.CertificatePEM()) {
		t.Fatal("cannot load generated CA")
	}
	client := tls.Client(clientConn, &tls.Config{
		RootCAs:    roots,
		ServerName: paymentHost,
		NextProtos: []string{"http/1.1"},
	})
	defer client.Close()

	request, err := http.NewRequest(http.MethodGet, "https://"+paymentHost+"/v1/orders/restore-123", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if err := request.Write(client); err != nil {
		t.Fatalf("write request: %v", err)
	}
	response, err := http.ReadResponse(bufio.NewReader(client), request)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", response.StatusCode)
	}
}

func TestSocks5Handshake(t *testing.T) {
	e, err := Start(t.TempDir(), "restore-123", true, false)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer e.Stop()

	conn, err := net.Dial("tcp", e.SocksAddress())
	if err != nil {
		t.Fatalf("dial SOCKS5: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte{5, 1, 0}); err != nil {
		t.Fatalf("write greeting: %v", err)
	}
	greeting := make([]byte, 2)
	if _, err := readFull(conn, greeting); err != nil {
		t.Fatalf("read greeting: %v", err)
	}
	if greeting[0] != 5 || greeting[1] != 0 {
		t.Fatalf("greeting = %v, want [5 0]", greeting)
	}

	if _, err := conn.Write([]byte{5, 1, 0, 1, 127, 0, 0, 1, 0, 1}); err != nil {
		t.Fatalf("write connect: %v", err)
	}
	reply := make([]byte, 10)
	if _, err := readFull(conn, reply); err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if reply[1] != 0 {
		t.Fatalf("reply code = %d, want success", reply[1])
	}
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		total += n
		if err != nil {
			return total, err
		}
	}
	return total, nil
}
