package mobile

import (
	"crypto/x509"
	"testing"
	"time"
)

func TestServerCertificateMatchesCAValidity(t *testing.T) {
	set, err := ensureCertificates(t.TempDir())
	if err != nil {
		t.Fatalf("ensureCertificates: %v", err)
	}
	leaf, err := x509.ParseCertificate(set.cert.Certificate[0])
	if err != nil {
		t.Fatalf("parse leaf: %v", err)
	}
	ca, err := x509.ParseCertificate(set.caDER)
	if err != nil {
		t.Fatalf("parse CA: %v", err)
	}
	if !leaf.NotAfter.Equal(ca.NotAfter) {
		t.Fatalf("leaf NotAfter = %v, want CA NotAfter %v", leaf.NotAfter, ca.NotAfter)
	}
	if ca.Subject.CommonName != caCommonName {
		t.Fatalf("CA common name = %q, want %q", ca.Subject.CommonName, caCommonName)
	}
	if leaf.NotAfter.Sub(time.Now()) < 9*365*24*time.Hour {
		t.Fatalf("leaf validity is shorter than nine years: %v", leaf.NotAfter)
	}
}
