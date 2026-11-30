package main

// Application state and actions: engine lifecycle, certificate store, system
// proxy, persisted settings.

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unsafe"

	core "brave-origin-proxy/mobile"
)

const (
	defaultOrderID = "TuiBrave-123"

	statusOff = iota
	statusBusy
	statusOn
	statusError
)

var safeID = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)

type settingsFile struct {
	OrderID string       `json:"orderId"`
	Proxy   *proxyBackup `json:"proxyBackup,omitempty"`
}

type app struct {
	hwnd uintptr

	orderID     string
	editFocused bool
	caret       int
	caretOn     bool

	hover   int
	pressed int

	eng       *core.Engine
	starting  bool
	status    string
	kind      int
	httpAddr  string
	socksAddr string

	logText    string
	logScroll  int
	autoScroll bool

	caDER           []byte
	certName        string
	certExpiry      string
	certFingerprint string
	certInstalled   bool

	settings settingsFile
	baseDir  string
	dataDir  string

	maximized   bool
	restoreRect rect
	hasRestore  bool

	pollTick int
}

func newApp() *app {
	a := &app{orderID: defaultOrderID, autoScroll: true, status: "Off"}
	cfg, err := os.UserConfigDir()
	if err != nil || cfg == "" {
		cfg = "."
	}
	a.baseDir = filepath.Join(cfg, "TuiBrave")
	a.dataDir = filepath.Join(a.baseDir, "data")
	return a
}

func (a *app) invalidate() {
	if a.hwnd != 0 {
		pInvalidateRect.Call(a.hwnd, 0, 0)
	}
}

func (a *app) bootstrap() {
	a.loadSettings()
	if strings.TrimSpace(a.orderID) == "" {
		a.orderID = defaultOrderID
	}
	a.caret = len([]rune(a.orderID))
	a.ensureCert()
	// A leftover backup means the app was killed while the proxy was on;
	// put the user's proxy settings back instead of leaving them hijacked.
	if a.settings.Proxy != nil {
		a.restoreSystemProxy()
	}
	a.status = "Off"
	a.kind = statusOff
}

func (a *app) settingsPath() string {
	return filepath.Join(a.baseDir, "settings.json")
}

func (a *app) loadSettings() {
	data, err := os.ReadFile(a.settingsPath())
	if err != nil {
		return
	}
	var s settingsFile
	if json.Unmarshal(data, &s) == nil {
		a.settings = s
		a.orderID = s.OrderID
	}
}

func (a *app) saveSettings() {
	a.settings.OrderID = a.orderID
	if err := os.MkdirAll(a.baseDir, 0o700); err != nil {
		return
	}
	data, err := json.MarshalIndent(a.settings, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(a.settingsPath(), data, 0o600)
}

func (a *app) ensureCert() {
	der, err := core.CertificateDER(a.dataDir)
	if err != nil {
		a.setError(err)
		return
	}
	a.caDER = der
	if fp, err := core.CertificateFingerprint(a.dataDir); err == nil {
		a.certFingerprint = fp
	}
	if cert, err := x509.ParseCertificate(der); err == nil {
		a.certName = cert.Subject.CommonName
		a.certExpiry = cert.NotAfter.Format("2 Jan 2006")
	}
	a.certInstalled = caInstalled(der)
}

func (a *app) setError(err error) {
	a.kind = statusError
	a.status = "Error"
	if err != nil {
		a.status = "Error — " + err.Error()
	}
	a.invalidate()
}

func (a *app) validOrderID() bool {
	return safeID.MatchString(strings.TrimSpace(a.orderID))
}

func (a *app) toggleProxy() {
	if a.eng != nil || a.starting {
		a.stopProxy()
		return
	}
	a.startProxy()
}

func (a *app) startProxy() {
	if a.eng != nil || a.starting {
		return
	}
	id := strings.TrimSpace(a.orderID)
	if !safeID.MatchString(id) {
		a.setError(errors.New("purchase ID may contain only letters, digits, . _ ~ -"))
		messageBox(a.hwnd,
			"The Purchase ID may contain only letters, digits, dots, underscores, tildes and dashes.",
			"TuiBrave", mbOK|mbIconWarn)
		return
	}
	a.orderID = id
	a.saveSettings()

	a.starting = true
	a.kind = statusBusy
	a.status = "Starting…"
	a.invalidate()

	eng, err := core.Start(a.dataDir, id, true, false)
	a.starting = false
	if err != nil {
		a.setError(err)
		messageBox(a.hwnd, "Could not start the proxy:\n\n"+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}
	a.eng = eng
	a.httpAddr = eng.WebProxyAddress()
	a.socksAddr = eng.SocksAddress()
	if err := a.enableSystemProxy(eng.WebProxyAddress()); err != nil {
		messageBox(a.hwnd,
			"The proxy is running, but the Windows system proxy could not be set:\n\n"+err.Error(),
			"TuiBrave", mbOK|mbIconWarn)
	}
	a.kind = statusOn
	a.status = "Running"
	a.logText = eng.Logs()
	a.autoScroll = true
	a.ensureCert()
	a.invalidate()
}

func (a *app) stopProxy() {
	if a.starting {
		return
	}
	if a.eng != nil {
		a.eng.Stop()
		a.eng = nil
	}
	a.httpAddr = ""
	a.socksAddr = ""
	a.restoreSystemProxy()
	a.kind = statusOff
	a.status = "Off"
	a.logText = ""
	a.logScroll = 0
	a.invalidate()
}

func (a *app) installCert() {
	if a.caDER == nil {
		a.ensureCert()
	}
	if a.caDER == nil {
		messageBox(a.hwnd, "The certificate could not be generated.", "TuiBrave", mbOK|mbIconError)
		return
	}
	if err := installCA(a.caDER); err != nil {
		messageBox(a.hwnd, "Could not install the certificate:\n\n"+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}
	a.certInstalled = true
	a.invalidate()
	messageBox(a.hwnd,
		"The certificate \""+a.certName+"\" is now trusted for the current Windows user.\n\n"+
			"Restart Brave so it picks up the new certificate.",
		"TuiBrave", mbOK|mbIconInfo|mbTopmost)
}

func (a *app) removeCert() {
	if a.caDER == nil {
		messageBox(a.hwnd, "There is no certificate to remove.", "TuiBrave", mbOK|mbIconInfo)
		return
	}
	removed, err := removeCA(a.caDER)
	if err != nil {
		messageBox(a.hwnd, "Could not remove the certificate:\n\n"+err.Error(), "TuiBrave", mbOK|mbIconError)
		return
	}
	a.certInstalled = caInstalled(a.caDER)
	a.invalidate()
	if !removed {
		messageBox(a.hwnd, "The certificate is not installed for the current user.", "TuiBrave", mbOK|mbIconInfo)
		return
	}
	messageBox(a.hwnd,
		"The certificate was removed from the current user's trusted root store.\n\n"+
			"Brave will reject the proxy's certificates until you install it again.",
		"TuiBrave", mbOK|mbIconInfo|mbTopmost)
}

func (a *app) poll() {
	a.pollTick++
	if a.eng != nil {
		if logs := a.eng.Logs(); logs != a.logText {
			a.logText = logs
			a.invalidate()
		}
	}
	if a.pollTick%4 == 0 && a.caDER != nil {
		if installed := caInstalled(a.caDER); installed != a.certInstalled {
			a.certInstalled = installed
			a.invalidate()
		}
	}
}

func (a *app) shutdown() {
	a.saveSettings()
	if a.eng != nil {
		a.eng.Stop()
		a.eng = nil
	}
	a.restoreSystemProxy()
}

// toggleMaximize fills the work area (not the whole monitor, so the taskbar
// stays visible) and restores the previous outer rectangle on the next click.
func (a *app) toggleMaximize() {
	if a.hwnd == 0 {
		return
	}
	if a.maximized {
		if a.hasRestore {
			r := a.restoreRect
			pSetWindowPos.Call(a.hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.width()), uintptr(r.height()), swpNoZOrder)
		}
		a.maximized = false
	} else {
		var r rect
		pGetWindowRect.Call(a.hwnd, uintptr(unsafe.Pointer(&r)))
		a.restoreRect = r
		a.hasRestore = true
		wa := workArea()
		pSetWindowPos.Call(a.hwnd, 0, uintptr(wa.left), uintptr(wa.top), uintptr(wa.width()), uintptr(wa.height()), swpNoZOrder)
		a.maximized = true
	}
	a.invalidate()
}

func (a *app) requestClose() {
	a.shutdown()
	if a.hwnd != 0 {
		pDestroyWindow.Call(a.hwnd)
	}
}
