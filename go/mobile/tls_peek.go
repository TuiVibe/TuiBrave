package mobile

import (
	"bufio"
	"errors"
)

var errNotTLS = errors.New("not a TLS client hello")

// peekClientHello reads (without consuming) the TLS ClientHello and returns
// the SNI host name. It lets the SOCKS5 server decide whether a connection
// addressed by IP belongs to one of the intercepted Brave hosts.
func peekClientHello(r *bufio.Reader) (string, error) {
	header, err := r.Peek(5)
	if err != nil {
		return "", err
	}
	if header[0] != 0x16 || header[1] != 0x03 {
		return "", errNotTLS
	}
	recordLen := int(header[3])<<8 | int(header[4])
	if recordLen < 4 || recordLen > 16*1024 {
		return "", errNotTLS
	}
	record, err := r.Peek(5 + recordLen)
	if err != nil {
		return "", err
	}
	return parseClientHelloSNI(record[5:])
}

func parseClientHelloSNI(record []byte) (string, error) {
	if len(record) < 4 || record[0] != 0x01 {
		return "", errNotTLS
	}
	helloLen := int(record[1])<<16 | int(record[2])<<8 | int(record[3])
	if 4+helloLen > len(record) {
		return "", errNotTLS
	}
	record = record[:4+helloLen]
	p := 4
	if len(record) < p+2+32+1 {
		return "", errNotTLS
	}
	p += 2 + 32 // legacy version + random
	sessionLen := int(record[p])
	p++
	if len(record) < p+sessionLen+2 {
		return "", errNotTLS
	}
	p += sessionLen
	cipherLen := int(record[p])<<8 | int(record[p+1])
	p += 2
	if len(record) < p+cipherLen+1 {
		return "", errNotTLS
	}
	p += cipherLen
	compressionLen := int(record[p])
	p++
	if len(record) < p+compressionLen {
		return "", errNotTLS
	}
	p += compressionLen
	if len(record) < p+2 {
		return "", errors.New("client hello has no extensions")
	}
	extensionsLen := int(record[p])<<8 | int(record[p+1])
	p += 2
	end := p + extensionsLen
	if end > len(record) {
		return "", errNotTLS
	}
	for p+4 <= end {
		extType := int(record[p])<<8 | int(record[p+1])
		length := int(record[p+2])<<8 | int(record[p+3])
		p += 4
		if p+length > end {
			return "", errNotTLS
		}
		if extType == 0 {
			return parseServerName(record[p : p+length])
		}
		p += length
	}
	return "", errors.New("client hello has no server name")
}

func parseServerName(b []byte) (string, error) {
	if len(b) < 2 {
		return "", errNotTLS
	}
	listLen := int(b[0])<<8 | int(b[1])
	if 2+listLen > len(b) {
		return "", errNotTLS
	}
	p := 2
	end := 2 + listLen
	for p+3 <= end {
		nameType := b[p]
		length := int(b[p+1])<<8 | int(b[p+2])
		p += 3
		if p+length > end {
			return "", errNotTLS
		}
		if nameType == 0 {
			return string(b[p : p+length]), nil
		}
		p += length
	}
	return "", errors.New("server name list is empty")
}
