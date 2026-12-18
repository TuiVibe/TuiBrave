package main

/*
#cgo darwin CFLAGS: -fobjc-arc -mmacosx-version-min=11.0
#cgo darwin LDFLAGS: -framework Cocoa -framework Foundation -framework Security -framework SystemConfiguration -mmacosx-version-min=11.0
#include <stdlib.h>
#include <stddef.h>

extern int tb_run_app(void);
extern char *tb_sysproxy_snapshot(void);
extern int tb_sysproxy_apply(const char *host, int port, char **err);
extern int tb_sysproxy_restore(const char *snapshot, char **err);
extern int tb_cert_installed(const unsigned char *der, size_t len);
extern void tb_free_string(void *p);
*/
import "C"

import (
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"unsafe"

	core "brave-origin-proxy/mobile"
)

const defaultOrderID = "TuiBrave-123"

const (
	statusOff = iota
	statusBusy
	statusOn
	statusError
)

var (
	safeID = regexp.MustCompile(`^[A-Za-z0-9._~-]+$`)

	// appVersion is injected by the release workflow via
	// -ldflags "-X main.appVersion=v1.0"; local builds keep "dev".
	appVersion = "dev"
)

type settingsFile struct {
	OrderID string  `json:"orderId"`
	Proxy   *string `json:"proxyBackup,omitempty"`
}

type app struct {
	mu sync.Mutex

	orderID string

	eng       *core.Engine
	starting  bool
	status    string
	kind      int
	httpAddr  string
	socksAddr string
	logText   string

	caDER           []byte
	certName        string
	certExpiry      string
	certFingerprint string
	certInstalled   bool

	settings settingsFile
	baseDir  string
	dataDir  string

	alert string
}

type uiState struct {
	OrderID         string `json:"orderId"`
	Status          string `json:"status"`
	Kind            int    `json:"kind"`
	HttpAddr        string `json:"httpAddr"`
	SocksAddr       string `json:"socksAddr"`
	Logs            string `json:"logs"`
	CertName        string `json:"certName"`
	CertExpiry      string `json:"certExpiry"`
	CertFingerprint string `json:"certFingerprint"`
	CertInstalled   bool   `json:"certInstalled"`
	Version         string `json:"version"`
	Alert           string `json:"alert,omitempty"`
}

var (
	appMu sync.Mutex
	gApp  *app
)

func newApp() *app {
	a := &app{orderID: defaultOrderID, status: "Off"}
	cfg, err := os.UserConfigDir()
	if err != nil || cfg == "" {
		if home, herr := os.UserHomeDir(); herr == nil {
			cfg = filepath.Join(home, "Library", "Application Support")
		} else {
			cfg = "."
		}
	}
	a.baseDir = filepath.Join(cfg, "TuiBrave")
	a.dataDir = filepath.Join(a.baseDir, "data")
	return a
}

func initApp() *app {
	appMu.Lock()
	defer appMu.Unlock()
	if gApp != nil {
		return gApp
	}
	a := newApp()
	gApp = a
	a.bootstrap()
	return a
}

func (a *app) bootstrap() {
	a.loadSettings()
	if strings.TrimSpace(a.orderID) == "" {
		a.orderID = defaultOrderID
	}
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
	a.certInstalled = certInstalled(der)
}

func (a *app) setError(err error) {
	a.kind = statusError
	a.status = "Error"
	if err != nil {
		a.status = "Error — " + err.Error()
	}
}

func (a *app) setAlert(msg string) {
	a.alert = msg
}

func (a *app) startProxy() {
	if a.eng != nil || a.starting {
		return
	}
	id := strings.TrimSpace(a.orderID)
	if !safeID.MatchString(id) {
		a.setError(errors.New("purchase ID may contain only letters, digits, . _ ~ -"))
		a.setAlert("The Purchase ID may contain only letters, digits, dots, underscores, tildes and dashes.")
		return
	}
	a.orderID = id
	a.saveSettings()

	a.starting = true
	a.kind = statusBusy
	a.status = "Starting…"

	eng, err := core.Start(a.dataDir, id, true, false)
	a.starting = false
	if err != nil {
		a.setError(err)
		a.setAlert("Could not start the proxy:\n\n" + err.Error())
		return
	}
	a.eng = eng
	a.httpAddr = eng.WebProxyAddress()
	a.socksAddr = eng.SocksAddress()
	a.logText = eng.Logs()
	if err := a.enableSystemProxy(eng.WebProxyAddress()); err != nil {
		a.setAlert("The proxy is running, but the macOS system proxy could not be set:\n\n" + err.Error())
	}
	a.kind = statusOn
	a.status = "Running"
	a.ensureCert()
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
}

func (a *app) toggleProxy() {
	if a.eng != nil || a.starting {
		a.stopProxy()
		return
	}
	a.startProxy()
}

func (a *app) poll() {
	if a.eng != nil {
		if logs := a.eng.Logs(); logs != a.logText {
			a.logText = logs
		}
	}
	if a.caDER != nil {
		if installed := certInstalled(a.caDER); installed != a.certInstalled {
			a.certInstalled = installed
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

func (a *app) state() uiState {
	s := uiState{
		OrderID:         a.orderID,
		Status:          a.status,
		Kind:            a.kind,
		HttpAddr:        a.httpAddr,
		SocksAddr:       a.socksAddr,
		Logs:            a.logText,
		CertName:        a.certName,
		CertExpiry:      a.certExpiry,
		CertFingerprint: a.certFingerprint,
		CertInstalled:   a.certInstalled,
		Version:         appVersion,
		Alert:           a.alert,
	}
	a.alert = ""
	return s
}

func (a *app) stateJSON() string {
	a.poll()
	data, err := json.Marshal(a.state())
	if err != nil {
		return "{}"
	}
	return string(data)
}

func (a *app) handleAction(action, arg string) string {
	switch action {
	case "setOrderID":
		if a.eng == nil && !a.starting {
			a.orderID = strings.TrimSpace(arg)
			a.saveSettings()
		}
	case "start":
		a.startProxy()
	case "stop":
		a.stopProxy()
	case "toggle":
		a.toggleProxy()
	case "installCert":
		a.installCert()
	case "removeCert":
		a.removeCert()
	case "shutdown":
		a.shutdown()
	}
	data, err := json.Marshal(a.state())
	if err != nil {
		return "{}"
	}
	return string(data)
}

func (a *app) enableSystemProxy(addr string) error {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	port, err := net.LookupPort("tcp", portStr)
	if err != nil {
		return err
	}
	if a.settings.Proxy == nil {
		raw := C.tb_sysproxy_snapshot()
		snapshot := strings.TrimSpace(C.GoString(raw))
		C.tb_free_string(unsafe.Pointer(raw))
		if snapshot != "" {
			a.settings.Proxy = &snapshot
		}
	}
	chost := C.CString(host)
	defer C.free(unsafe.Pointer(chost))
	var cerr *C.char
	rc := C.tb_sysproxy_apply(chost, C.int(port), &cerr)
	if rc != 0 {
		msg := "could not apply system proxy"
		if cerr != nil {
			msg = C.GoString(cerr)
			C.tb_free_string(unsafe.Pointer(cerr))
		}
		return errors.New(msg)
	}
	a.saveSettings()
	return nil
}

func (a *app) restoreSystemProxy() {
	if a.settings.Proxy == nil {
		return
	}
	snapshot := *a.settings.Proxy
	if strings.TrimSpace(snapshot) != "" {
		cs := C.CString(snapshot)
		defer C.free(unsafe.Pointer(cs))
		var cerr *C.char
		if rc := C.tb_sysproxy_restore(cs, &cerr); rc != 0 && cerr != nil {
			C.tb_free_string(unsafe.Pointer(cerr))
		}
	}
	a.settings.Proxy = nil
	a.saveSettings()
}

func loginKeychain() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "login.keychain-db"
	}
	return filepath.Join(home, "Library", "Keychains", "login.keychain-db")
}

func writeTempCert(der []byte) (string, error) {
	f, err := os.CreateTemp("", "tuibrave-ca-*.der")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if _, err := f.Write(der); err != nil {
		_ = f.Close()
		_ = os.Remove(name)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(name)
		return "", err
	}
	return name, nil
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func runSecurityAdmin(args string) error {
	script := fmt.Sprintf(`do shell script "/usr/bin/security %s" with administrator privileges`, args)
	out, err := exec.Command("/usr/bin/osascript", "-e", script).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func certInstalled(der []byte) bool {
	if len(der) == 0 {
		return false
	}
	return C.tb_cert_installed((*C.uchar)(unsafe.Pointer(&der[0])), C.size_t(len(der))) != 0
}

func (a *app) installCert() {
	if a.caDER == nil {
		a.ensureCert()
	}
	if a.caDER == nil {
		a.setAlert("The certificate could not be generated.")
		return
	}
	path, err := writeTempCert(a.caDER)
	if err != nil {
		a.setAlert("Could not write the certificate:\n\n" + err.Error())
		return
	}
	defer os.Remove(path)

	cmd := exec.Command("/usr/bin/security", "add-trusted-cert", "-r", "trustRoot",
		"-k", loginKeychain(), path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		args := fmt.Sprintf("add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain %s", shellQuote(path))
		if adminErr := runSecurityAdmin(args); adminErr != nil {
			a.setAlert("Could not install the certificate:\n\n" +
				strings.TrimSpace(string(out)) + "\n" + adminErr.Error())
			return
		}
	}
	a.certInstalled = certInstalled(a.caDER)
	if !a.certInstalled {
		// Some macOS versions update trust settings asynchronously.
		a.certInstalled = certInstalled(a.caDER)
	}
	a.setAlert("The certificate \"" + a.certName + "\" is now trusted.\n\n" +
		"Restart Brave so it picks up the new certificate.")
}

func (a *app) removeCert() {
	if a.caDER == nil {
		a.setAlert("There is no certificate to remove.")
		return
	}
	path, err := writeTempCert(a.caDER)
	if err != nil {
		a.setAlert("Could not write the certificate:\n\n" + err.Error())
		return
	}
	defer os.Remove(path)

	_ = exec.Command("/usr/bin/security", "remove-trusted-cert", path).Run()
	_ = exec.Command("/usr/bin/security", "delete-certificate", "-c", "TuiBrave", loginKeychain()).Run()

	if certInstalled(a.caDER) {
		args := fmt.Sprintf("remove-trusted-cert -d %s", shellQuote(path))
		_ = runSecurityAdmin(args)
		args = "delete-certificate -c TuiBrave /Library/Keychains/System.keychain"
		_ = runSecurityAdmin(args)
	}
	installed := certInstalled(a.caDER)
	a.certInstalled = installed
	if installed {
		a.setAlert("Could not remove the certificate from the trusted root store.")
		return
	}
	a.setAlert("The certificate was removed from the trusted root store.\n\n" +
		"Brave will reject the proxy's certificates until you install it again.")
}

//export GoStateJSON
func GoStateJSON() *C.char {
	a := initApp()
	appMu.Lock()
	defer appMu.Unlock()
	return C.CString(a.stateJSON())
}

//export GoAction
func GoAction(action *C.char, arg *C.char) *C.char {
	a := initApp()
	appMu.Lock()
	defer appMu.Unlock()
	act := ""
	if action != nil {
		act = C.GoString(action)
	}
	argument := ""
	if arg != nil {
		argument = C.GoString(arg)
	}
	return C.CString(a.handleAction(act, argument))
}

//export GoFree
func GoFree(p unsafe.Pointer) {
	C.free(p)
}

func main() {
	initApp()
	runtime.LockOSThread()
	C.tb_run_app()
	appMu.Lock()
	if gApp != nil {
		gApp.shutdown()
	}
	appMu.Unlock()
}
