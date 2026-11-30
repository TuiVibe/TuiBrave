package main

// Windows certificate store helpers. The CA is trusted for the current user
// only (no elevation) by adding it to the per-user Root store via CryptoAPI.

import (
	"bytes"
	"errors"
	"unsafe"
)

func openUserRoot() (uintptr, error) {
	h, _, err := pCertOpenStore.Call(
		certStoreProvSystem,
		0,
		0,
		certSystemStoreCurrentUser,
		uintptr(unsafe.Pointer(utf16ptr("ROOT"))),
	)
	if h == 0 {
		if err == nil || err.Error() == "The operation completed successfully." {
			err = errors.New("could not open the current user's Root store")
		}
		return 0, err
	}
	return h, nil
}

func installCA(der []byte) error {
	if len(der) == 0 {
		return errors.New("empty certificate")
	}
	h, err := openUserRoot()
	if err != nil {
		return err
	}
	defer pCertCloseStore.Call(h, 0)
	r, _, callErr := pCertAddEncoded.Call(
		h,
		x509AsnEncoding|pkcs7AsnEncoding,
		uintptr(unsafe.Pointer(&der[0])),
		uintptr(len(der)),
		certStoreAddReplaceExisting,
		0,
	)
	if r == 0 {
		return callErr
	}
	return nil
}

func caInstalled(der []byte) bool {
	if len(der) == 0 {
		return false
	}
	h, err := openUserRoot()
	if err != nil {
		return false
	}
	defer pCertCloseStore.Call(h, 0)
	var prev uintptr
	for {
		ctx, _, _ := pCertEnumCerts.Call(h, prev)
		if ctx == 0 {
			return false
		}
		c := (*certContext)(uintptrToPointer(ctx))
		if c.pbCertEncoded != nil && int(c.cbCertEncoded) == len(der) {
			if bytes.Equal(unsafe.Slice(c.pbCertEncoded, len(der)), der) {
				return true
			}
		}
		prev = ctx
	}
}

func removeCA(der []byte) (bool, error) {
	if len(der) == 0 {
		return false, nil
	}
	h, err := openUserRoot()
	if err != nil {
		return false, err
	}
	defer pCertCloseStore.Call(h, 0)
	removed := false
	var prev uintptr
	for {
		ctx, _, _ := pCertEnumCerts.Call(h, prev)
		if ctx == 0 {
			return removed, nil
		}
		c := (*certContext)(uintptrToPointer(ctx))
		if c.pbCertEncoded != nil && int(c.cbCertEncoded) == len(der) &&
			bytes.Equal(unsafe.Slice(c.pbCertEncoded, len(der)), der) {
			r, _, callErr := pCertDeleteCert.Call(ctx)
			if r == 0 {
				return removed, callErr
			}
			// CertDeleteCertificateFromStore frees the context.
			removed = true
			prev = 0
			continue
		}
		prev = ctx
	}
}
