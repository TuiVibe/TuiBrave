package mobile

import (
	"encoding/json"
	"net/http"
	"strings"
)

// This page is served only for the explicit account Origin recovery URL.
// It does not accept or request email addresses, passwords, or receipt data.
const mobileRestoreHTML = `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>Brave Origin restore</title>
<style>body{font-family:system-ui,sans-serif;max-width:38rem;margin:12vh auto;padding:0 1.25rem;line-height:1.6}button{font:inherit;padding:.7rem 1.2rem}#status[data-state=error]{color:#a41919}#status[data-state=success]{color:#126426}</style></head>
<body><h1>Brave Origin restore</h1><p>This page is served by the local on-device proxy. It uses Brave's own restore functions.</p>
<button type="button" id="restore">Restore</button><p id="status" data-state="idle" role="status" aria-live="polite"></p>
<script>
const orderID = __ORDER_ID__;
const button = document.getElementById('restore');
const status = document.getElementById('status');
function report(state, text) { status.dataset.state = state; status.textContent = text; }
function objectResult(value) {
  if (typeof value === 'string') { try { return JSON.parse(value); } catch (_) { return null; } }
  return value;
}
button.addEventListener('click', async () => {
  button.disabled = true;
  report('working', 'Restoring…');
  try {
    const api = globalThis.chrome && globalThis.chrome.braveSkus;
    if (!api || typeof api.refresh_order !== 'function' || typeof api.fetch_order_credentials !== 'function' || typeof api.credential_summary !== 'function') {
      throw new Error('Brave restore functions are unavailable. Open this page inside Brave.');
    }
    const order = objectResult(await api.refresh_order(orderID));
    if (!order || typeof order !== 'object' || order.id !== orderID || order.status !== 'paid') {
      throw new Error('The order could not be verified.');
    }
    await api.fetch_order_credentials(orderID);
    const summary = objectResult(await api.credential_summary('origin.brave.com'));
    if (!summary || typeof summary !== 'object' || summary.active !== true || !Number.isFinite(summary.remaining_credential_count) || summary.remaining_credential_count <= 0) {
      throw new Error('No active credential was reported.');
    }
    report('success', 'Restore finished. Return to Brave and check the Origin state.');
  } catch (error) {
    report('error', error && error.message ? error.message : 'Restore failed.');
  } finally { button.disabled = false; }
});
</script></body></html>`

func (e *Engine) serveMobileRestore(w http.ResponseWriter) {
	// JSON marshaling also escapes HTML-sensitive characters if the order ID
	// is ever supplied outside the CLI's restricted character set.
	orderID, err := json.Marshal(e.orderID)
	if err != nil {
		http.Error(w, "cannot create restore page", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; base-uri 'none'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(strings.Replace(mobileRestoreHTML, "__ORDER_ID__", string(orderID), 1)))
}
