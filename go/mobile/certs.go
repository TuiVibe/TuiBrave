package mobile

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	paymentHost  = "payment.rewards.brave.com"
	accountHost  = "account.brave.com"
	caCommonName = "TuiBrave"
)

// certMu serialises certificate generation so the UI and the VPN service can
// both ask for the CA at the same time without racing on the files.
var certMu sync.Mutex

type certificateSet struct {
	cert        tls.Certificate
	caPEM       []byte
	caDER       []byte
	fingerprint string
}

// CertificateDER creates or loads the local CA and returns its DER encoding.
// Android's certificate installer expects DER bytes.
func CertificateDER(dataDir string) ([]byte, error) {
	set, err := ensureCertificates(dataDir)
	if err != nil {
		return nil, err
	}
	return set.caDER, nil
}

// CertificatePEM creates or loads the local CA and returns PEM text.
func CertificatePEM(dataDir string) ([]byte, error) {
	set, err := ensureCertificates(dataDir)
	if err != nil {
		return nil, err
	}
	return set.caPEM, nil
}

// CertificateFingerprint returns the SHA-256 fingerprint of the local CA.
func CertificateFingerprint(dataDir string) (string, error) {
	set, err := ensureCertificates(dataDir)
	if err != nil {
		return "", err
	}
	return set.fingerprint, nil
}

func ensureCertificates(dataDir string) (*certificateSet, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("data directory is required")
	}
	certMu.Lock()
	defer certMu.Unlock()

	dir := filepath.Join(dataDir, "pki")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	caCertPath := filepath.Join(dir, "ca.crt")
	caKeyPath := filepath.Join(dir, "ca.key")
	serverCertPath := filepath.Join(dir, "server.crt")
	serverKeyPath := filepath.Join(dir, "server.key")

	ca, caKey, err := loadOrCreateCA(caCertPath, caKeyPath)
	if err != nil {
		return nil, err
	}
	server, err := loadOrCreateServerCert(serverCertPath, serverKeyPath, ca, caKey)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(ca.Raw)
	return &certificateSet{
		cert:        *server,
		caPEM:       pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}),
		caDER:       ca.Raw,
		fingerprint: formatFingerprint(sum[:]),
	}, nil
}

func loadOrCreateCA(certPath, keyPath string) (*x509.Certificate, *rsa.PrivateKey, error) {
	if ca, key, err := loadCA(certPath, keyPath); err == nil {
		return ca, key, nil
	}
	_ = os.Remove(certPath)
	_ = os.Remove(keyPath)

	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	serial, err := newSerial()
	if err != nil {
		return nil, nil, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: caCommonName, Organization: []string{caCommonName}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return nil, nil, err
	}
	if err := writeFileAtomic(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})); err != nil {
		return nil, nil, err
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}
	return ca, key, nil
}

func loadCA(certPath, keyPath string) (*x509.Certificate, *rsa.PrivateKey, error) {
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, nil, err
	}
	ca, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, nil, err
	}
	if !ca.IsCA || ca.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, nil, errors.New("stored certificate is not a signing CA")
	}
	if ca.Subject.CommonName != caCommonName {
		return nil, nil, errors.New("stored CA has a different name")
	}
	now := time.Now()
	if now.Before(ca.NotBefore) || now.Add(24*time.Hour).After(ca.NotAfter) {
		return nil, nil, errors.New("stored CA is expired")
	}
	key, ok := pair.PrivateKey.(*rsa.PrivateKey)
	if !ok {
		return nil, nil, errors.New("stored CA key is not RSA")
	}
	return ca, key, nil
}

func loadOrCreateServerCert(certPath, keyPath string, ca *x509.Certificate, caKey *rsa.PrivateKey) (*tls.Certificate, error) {
	if pair, err := loadServerCert(certPath, keyPath, ca); err == nil {
		return pair, nil
	}
	_ = os.Remove(certPath)
	_ = os.Remove(keyPath)

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	serial, err := newSerial()
	if err != nil {
		return nil, err
	}
	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: paymentHost},
		DNSNames:              []string{paymentHost, accountHost},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              ca.NotAfter,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		return nil, err
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := writeFileAtomic(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: private})); err != nil {
		return nil, err
	}
	return loadServerCert(certPath, keyPath, ca)
}

func loadServerCert(certPath, keyPath string, ca *x509.Certificate) (*tls.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(certPath, keyPath)
	if err != nil {
		return nil, err
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, err
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	for _, host := range []string{paymentHost, accountHost} {
		if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: host, CurrentTime: time.Now()}); err != nil {
			return nil, err
		}
	}
	if time.Now().Add(24 * time.Hour).After(leaf.NotAfter) {
		return nil, errors.New("stored server certificate expires soon")
	}
	// Older builds issued one-year leaves; re-issue them so the leaf lives as
	// long as the CA.
	if leaf.NotAfter.Before(ca.NotAfter.Add(-time.Hour)) {
		return nil, errors.New("stored server certificate is shorter than the CA validity")
	}
	return &pair, nil
}

func newSerial() (*big.Int, error) {
	return rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func formatFingerprint(sum []byte) string {
	parts := make([]string, len(sum))
	for i, b := range sum {
		parts[i] = fmt.Sprintf("%02X", b)
	}
	return strings.Join(parts, ":")
}
