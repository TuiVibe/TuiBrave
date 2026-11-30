package mobile

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	socksVersion     = 0x05
	socksNoAuth      = 0x00
	socksCmdConnect  = 0x01
	socksCmdUDP      = 0x03
	socksAtypIPv4    = 0x01
	socksAtypDomain  = 0x03
	socksAtypIPv6    = 0x04
	socksRepSuccess  = 0x00
	socksRepFailure  = 0x01
	socksRepCommand  = 0x07
	socksRepAddrType = 0x08
)

func (e *Engine) serveSOCKS(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		if !e.track(conn) {
			_ = conn.Close()
			return
		}
		go func(c net.Conn) {
			defer e.untrack(c)
			e.handleSOCKS(c)
		}(conn)
	}
}

func (e *Engine) handleSOCKS(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	br := bufio.NewReaderSize(conn, 32*1024)

	greeting := make([]byte, 2)
	if _, err := io.ReadFull(br, greeting); err != nil {
		return
	}
	if greeting[0] != socksVersion {
		return
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		if method == socksNoAuth {
			noAuth = true
			break
		}
	}
	if !noAuth {
		_, _ = conn.Write([]byte{socksVersion, 0xff})
		return
	}
	if _, err := conn.Write([]byte{socksVersion, socksNoAuth}); err != nil {
		return
	}

	request := make([]byte, 4)
	if _, err := io.ReadFull(br, request); err != nil {
		return
	}
	if request[0] != socksVersion {
		return
	}
	host, port, err := readSocksAddr(br, request[3])
	if err != nil {
		_ = writeSocksReply(conn, socksRepAddrType, nil)
		return
	}
	_ = conn.SetDeadline(time.Time{})

	switch request[1] {
	case socksCmdConnect:
		if err := writeSocksReply(conn, socksRepSuccess, nil); err != nil {
			return
		}
		e.handleSocksConnect(conn, br, net.JoinHostPort(host, strconv.Itoa(port)))
	case socksCmdUDP:
		e.handleSocksUDP(conn)
	default:
		_ = writeSocksReply(conn, socksRepCommand, nil)
	}
}

func (e *Engine) handleSocksConnect(conn net.Conn, br *bufio.Reader, target string) {
	client := &bufferedConn{Conn: conn, reader: br}

	_, port, _ := net.SplitHostPort(target)
	if port == "443" {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		sni, err := peekClientHello(br)
		_ = conn.SetReadDeadline(time.Time{})
		if err == nil && e.shouldIntercept(sni) {
			e.logf("intercepting %s (SOCKS5)", sni)
			e.serveInterceptedTLS(client, sni)
			return
		}
	}

	if e.offline {
		e.logf("offline: refused %s", target)
		return
	}
	upstream, err := net.DialTimeout("tcp", target, 15*time.Second)
	if err != nil {
		e.logf("upstream dial failed for %s: %v", target, err)
		return
	}
	if !e.track(upstream) {
		_ = upstream.Close()
		return
	}
	defer e.untrack(upstream)
	relay(client, upstream)
}

func readSocksAddr(r *bufio.Reader, atyp byte) (string, int, error) {
	switch atyp {
	case socksAtypIPv4:
		buf := make([]byte, 4+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", 0, err
		}
		return net.IP(buf[:4]).String(), int(binary.BigEndian.Uint16(buf[4:])), nil
	case socksAtypIPv6:
		buf := make([]byte, 16+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", 0, err
		}
		return net.IP(buf[:16]).String(), int(binary.BigEndian.Uint16(buf[16:])), nil
	case socksAtypDomain:
		length, err := r.ReadByte()
		if err != nil {
			return "", 0, err
		}
		buf := make([]byte, int(length)+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return "", 0, err
		}
		return string(buf[:length]), int(binary.BigEndian.Uint16(buf[length:])), nil
	default:
		return "", 0, errors.New("unsupported address type")
	}
}

func writeSocksReply(w io.Writer, rep byte, addr *net.UDPAddr) error {
	buf := []byte{socksVersion, rep, 0x00}
	if addr == nil || addr.IP == nil {
		buf = append(buf, socksAtypIPv4, 0, 0, 0, 0, 0, 0)
		return writeAll(w, buf)
	}
	if ip4 := addr.IP.To4(); ip4 != nil {
		buf = append(buf, socksAtypIPv4)
		buf = append(buf, ip4...)
	} else {
		buf = append(buf, socksAtypIPv6)
		buf = append(buf, addr.IP.To16()...)
	}
	buf = binary.BigEndian.AppendUint16(buf, uint16(addr.Port))
	return writeAll(w, buf)
}

func writeAll(w io.Writer, b []byte) error {
	_, err := w.Write(b)
	return err
}

type udpAssociation struct {
	engine   *Engine
	conn     *net.UDPConn
	mu       sync.Mutex
	sessions map[string]*udpSession
}

type udpSession struct {
	conn   *net.UDPConn
	client *net.UDPAddr
	assoc  *udpAssociation
}

func (e *Engine) handleSocksUDP(ctrl net.Conn) {
	relayConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		_ = writeSocksReply(ctrl, socksRepFailure, nil)
		return
	}
	defer relayConn.Close()
	if err := writeSocksReply(ctrl, socksRepSuccess, relayConn.LocalAddr().(*net.UDPAddr)); err != nil {
		return
	}
	association := &udpAssociation{engine: e, conn: relayConn, sessions: make(map[string]*udpSession)}
	go func() {
		_, _ = io.Copy(io.Discard, ctrl)
		_ = relayConn.Close()
	}()
	association.run()
}

func (a *udpAssociation) run() {
	defer a.closeAll()
	buf := make([]byte, 64*1024)
	for {
		n, from, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		host, port, payload, ok := parseSocksUDP(buf[:n])
		if !ok || len(payload) == 0 {
			continue
		}
		// Dropping QUIC keeps the intercepted hosts on TCP, where the local
		// CA can terminate TLS. Browsers fall back automatically.
		if port == 443 {
			continue
		}
		if a.engine.offline {
			continue
		}
		session := a.session(host, port, from)
		if session == nil {
			continue
		}
		_, _ = session.conn.Write(payload)
	}
}

func (a *udpAssociation) session(host string, port int, client *net.UDPAddr) *udpSession {
	key := net.JoinHostPort(host, strconv.Itoa(port))
	a.mu.Lock()
	defer a.mu.Unlock()
	if existing, ok := a.sessions[key]; ok {
		return existing
	}
	addr, err := net.ResolveUDPAddr("udp", key)
	if err != nil {
		return nil
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil
	}
	session := &udpSession{conn: conn, client: client, assoc: a}
	a.sessions[key] = session
	go session.readLoop()
	return session
}

func (a *udpAssociation) closeAll() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, session := range a.sessions {
		_ = session.conn.Close()
	}
	a.sessions = map[string]*udpSession{}
}

func (s *udpSession) readLoop() {
	buf := make([]byte, 64*1024)
	for {
		_ = s.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		n, err := s.conn.Read(buf)
		if err != nil {
			return
		}
		remote, ok := s.conn.RemoteAddr().(*net.UDPAddr)
		if !ok {
			return
		}
		packet := encodeSocksUDP(remote, buf[:n])
		if _, err := s.assoc.conn.WriteToUDP(packet, s.client); err != nil {
			return
		}
	}
}

func parseSocksUDP(b []byte) (string, int, []byte, bool) {
	if len(b) < 4 || b[0] != 0 || b[1] != 0 {
		return "", 0, nil, false
	}
	if b[2] != 0 { // fragmented datagrams are not supported
		return "", 0, nil, false
	}
	p := 4
	var host string
	switch b[3] {
	case socksAtypIPv4:
		if len(b) < p+4+2 {
			return "", 0, nil, false
		}
		host = net.IP(b[p : p+4]).String()
		p += 4
	case socksAtypIPv6:
		if len(b) < p+16+2 {
			return "", 0, nil, false
		}
		host = net.IP(b[p : p+16]).String()
		p += 16
	case socksAtypDomain:
		if len(b) < p+1 {
			return "", 0, nil, false
		}
		length := int(b[p])
		p++
		if len(b) < p+length+2 {
			return "", 0, nil, false
		}
		host = string(b[p : p+length])
		p += length
	default:
		return "", 0, nil, false
	}
	port := int(binary.BigEndian.Uint16(b[p:]))
	p += 2
	return host, port, b[p:], true
}

func encodeSocksUDP(addr *net.UDPAddr, payload []byte) []byte {
	buf := []byte{0, 0, 0}
	if ip4 := addr.IP.To4(); ip4 != nil {
		buf = append(buf, socksAtypIPv4)
		buf = append(buf, ip4...)
	} else {
		buf = append(buf, socksAtypIPv6)
		buf = append(buf, addr.IP.To16()...)
	}
	buf = binary.BigEndian.AppendUint16(buf, uint16(addr.Port))
	return append(buf, payload...)
}
