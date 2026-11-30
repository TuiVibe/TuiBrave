package main

// Windows system proxy (WinINET / HKCU) so Brave and other Chromium apps route
// through the local proxy while the switch is on. The previous values are
// backed up in settings.json and restored when the proxy stops.

import (
	"golang.org/x/sys/windows/registry"
)

const inetSettingsKey = `Software\Microsoft\Windows\CurrentVersion\Internet Settings`

type proxyBackup struct {
	Enable      uint32 `json:"enable"`
	Server      string `json:"server"`
	Override    string `json:"override"`
	HadServer   bool   `json:"hadServer"`
	HadOverride bool   `json:"hadOverride"`
}

func readProxySettings() (proxyBackup, error) {
	var b proxyBackup
	k, err := registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, registry.QUERY_VALUE)
	if err != nil {
		return b, err
	}
	defer k.Close()
	if v, _, err := k.GetIntegerValue("ProxyEnable"); err == nil {
		b.Enable = uint32(v)
	}
	if v, _, err := k.GetStringValue("ProxyServer"); err == nil {
		b.Server = v
		b.HadServer = true
	}
	if v, _, err := k.GetStringValue("ProxyOverride"); err == nil {
		b.Override = v
		b.HadOverride = true
	}
	return b, nil
}

func writeProxySettings(b proxyBackup) error {
	k, err := registry.OpenKey(registry.CURRENT_USER, inetSettingsKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if err := k.SetDWordValue("ProxyEnable", b.Enable); err != nil {
		return err
	}
	if b.HadServer {
		if err := k.SetStringValue("ProxyServer", b.Server); err != nil {
			return err
		}
	} else {
		_ = k.DeleteValue("ProxyServer")
	}
	if b.HadOverride {
		if err := k.SetStringValue("ProxyOverride", b.Override); err != nil {
			return err
		}
	} else {
		_ = k.DeleteValue("ProxyOverride")
	}
	return nil
}

func notifyProxyChange() {
	pInternetSetOption.Call(0, internetOptionSettingsChanged, 0, 0)
	pInternetSetOption.Call(0, internetOptionRefresh, 0, 0)
}

func (a *app) enableSystemProxy(addr string) error {
	cur, err := readProxySettings()
	if err != nil {
		return err
	}
	if a.settings.Proxy == nil {
		backup := cur
		a.settings.Proxy = &backup
	}
	next := proxyBackup{
		Enable:      1,
		Server:      addr,
		Override:    "<local>;localhost;127.*;10.*;172.16.*;192.168.*",
		HadServer:   true,
		HadOverride: true,
	}
	if cur.HadOverride && cur.Override != "" {
		next.Override = cur.Override
	}
	if err := writeProxySettings(next); err != nil {
		return err
	}
	a.saveSettings()
	notifyProxyChange()
	return nil
}

func (a *app) restoreSystemProxy() {
	if a.settings.Proxy == nil {
		return
	}
	_ = writeProxySettings(*a.settings.Proxy)
	a.settings.Proxy = nil
	a.saveSettings()
	notifyProxyChange()
}
