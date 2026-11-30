//go:build android

package mobile

import (
	"errors"
	"fmt"
	"strconv"
	"sync"

	"gvisor.dev/gvisor/pkg/tcpip/stack"

	"github.com/xjasonlyu/tun2socks/v2/core"
	"github.com/xjasonlyu/tun2socks/v2/core/device"
	"github.com/xjasonlyu/tun2socks/v2/core/device/fdbased"
	"github.com/xjasonlyu/tun2socks/v2/proxy"
	"github.com/xjasonlyu/tun2socks/v2/tunnel"
)

var (
	tunnelMu     sync.Mutex
	tunnelStack  *stack.Stack
	tunnelDevice device.Device
)

// StartTunnel forwards the Android VPN interface to the loopback SOCKS5 proxy.
// The file descriptor is owned by the tunnel afterwards and closed by
// StopTunnel.
func StartTunnel(fd int, socksAddress string, mtu int) error {
	tunnelMu.Lock()
	defer tunnelMu.Unlock()
	if tunnelStack != nil {
		return errors.New("tunnel is already running")
	}
	if fd < 0 {
		return errors.New("invalid VPN file descriptor")
	}
	if socksAddress == "" {
		return errors.New("SOCKS5 address is required")
	}
	if mtu <= 0 {
		mtu = 1500
	}
	dev, err := fdbased.Open(strconv.Itoa(fd), uint32(mtu), 0)
	if err != nil {
		return fmt.Errorf("open VPN interface: %w", err)
	}
	dialer, err := proxy.NewSocks5(socksAddress, "", "")
	if err != nil {
		dev.Close()
		return err
	}
	tunnel.T().SetDialer(dialer)
	st, err := core.CreateStack(&core.Config{
		LinkEndpoint:     dev,
		TransportHandler: tunnel.T(),
	})
	if err != nil {
		dev.Close()
		return fmt.Errorf("create network stack: %w", err)
	}
	tunnelStack = st
	tunnelDevice = dev
	return nil
}

// StopTunnel closes the VPN interface and its network stack.
func StopTunnel() {
	tunnelMu.Lock()
	defer tunnelMu.Unlock()
	if tunnelDevice != nil {
		tunnelDevice.Close()
	}
	if tunnelStack != nil {
		tunnelStack.Close()
		tunnelStack.Wait()
	}
	tunnelStack = nil
	tunnelDevice = nil
}
