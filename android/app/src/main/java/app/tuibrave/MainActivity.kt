package app.tuibrave

import android.content.Intent
import android.content.SharedPreferences
import android.net.Uri
import android.net.VpnService
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.security.KeyChain
import android.util.Base64
import android.view.View
import android.widget.Toast
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.widget.doAfterTextChanged
import com.google.android.material.dialog.MaterialAlertDialogBuilder
import app.tuibrave.databinding.ActivityMainBinding
import mobile.Mobile
import java.util.concurrent.Executors

class MainActivity : AppCompatActivity() {

    private lateinit var binding: ActivityMainBinding
    private lateinit var prefs: SharedPreferences
    private val io = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())

    private var pendingOrderId: String? = null
    private var caDer: ByteArray? = null
    private var caName: String? = null
    private var syncingSwitch = false
    private var lastSeq = -1

    private val vpnConsent = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val orderId = pendingOrderId
        pendingOrderId = null
        if (result.resultCode == RESULT_OK && orderId != null) {
            ProxyVpnService.start(this, orderId, mobileWeb = true)
            binding.vpnStatus.setText(R.string.status_starting)
        } else {
            syncSwitch(false)
            binding.vpnStatus.setText(R.string.status_consent_denied)
        }
    }

    private val installCertLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        main.postDelayed({ refreshCertificate() }, 500)
    }

    private val saveCertLauncher = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) { result ->
        val uri: Uri? = result.data?.data
        val der = caDer
        if (result.resultCode != RESULT_OK || uri == null || der == null) {
            return@registerForActivityResult
        }
        io.execute {
            val saved = try {
                contentResolver.openOutputStream(uri)?.use { it.write(toPem(der)) } != null
            } catch (t: Throwable) {
                false
            }
            runOnUiThread {
                if (saved) {
                    showManualInstallDialog(getString(R.string.cert_saved))
                } else {
                    showManualInstallDialog(getString(R.string.cert_save_failed))
                }
            }
        }
    }

    private val poller = object : Runnable {
        override fun run() {
            val seq = ProxyVpnService.stateSeq
            if (seq != lastSeq) {
                lastSeq = seq
                val state = ProxyVpnService.state
                syncSwitch(state == ProxyVpnService.STATE_STARTING || state == ProxyVpnService.STATE_ON)
            }
            val status = ProxyVpnService.status.ifEmpty { getString(R.string.status_off) }
            if (binding.vpnStatus.text.toString() != status) {
                binding.vpnStatus.text = status
            }
            val logs = ProxyVpnService.snapshotLogs().ifEmpty { getString(R.string.log_empty) }
            if (binding.logView.text.toString() != logs) {
                binding.logView.text = logs
                binding.logScroll.post { binding.logScroll.fullScroll(View.FOCUS_DOWN) }
            }
            main.postDelayed(this, 700)
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        binding = ActivityMainBinding.inflate(layoutInflater)
        setContentView(binding.root)
        prefs = getSharedPreferences(PREFS, MODE_PRIVATE)

        val savedOrderId = prefs.getString(KEY_ORDER_ID, null)
        binding.orderIdInput.setText(if (savedOrderId.isNullOrBlank()) DEFAULT_ORDER_ID else savedOrderId)
        binding.orderIdInput.doAfterTextChanged {
            binding.orderIdLayout.error = null
            prefs.edit().putString(KEY_ORDER_ID, it?.toString()?.trim().orEmpty()).apply()
        }

        binding.vpnSwitch.setOnCheckedChangeListener { _, checked ->
            if (syncingSwitch) return@setOnCheckedChangeListener
            if (checked) requestVpnStart() else ProxyVpnService.stop(this)
        }

        binding.installCertButton.setOnClickListener { installCertificate() }
        binding.saveCertButton.setOnClickListener { saveCertificate() }
        binding.removeCertButton.setOnClickListener { showRemoveCertificateDialog() }

        refreshCertificate()
    }

    override fun onResume() {
        super.onResume()
        lastSeq = ProxyVpnService.stateSeq
        val state = ProxyVpnService.state
        syncSwitch(state == ProxyVpnService.STATE_STARTING || state == ProxyVpnService.STATE_ON)
        main.post(poller)
        refreshCertificate()
    }

    override fun onPause() {
        main.removeCallbacks(poller)
        super.onPause()
    }

    override fun onDestroy() {
        main.removeCallbacks(poller)
        io.shutdown()
        super.onDestroy()
    }

    private fun requestVpnStart() {
        val orderId = binding.orderIdInput.text?.toString()?.trim().orEmpty()
        if (!ORDER_ID.matches(orderId)) {
            binding.orderIdLayout.error = getString(R.string.order_id_error)
            syncSwitch(false)
            return
        }
        binding.orderIdLayout.error = null
        prefs.edit().putString(KEY_ORDER_ID, orderId).apply()

        val consent = try {
            VpnService.prepare(this)
        } catch (t: Throwable) {
            null
        }
        if (consent != null) {
            pendingOrderId = orderId
            vpnConsent.launch(consent)
        } else {
            ProxyVpnService.start(this, orderId, mobileWeb = true)
            binding.vpnStatus.setText(R.string.status_starting)
        }
    }

    private fun refreshCertificate() {
        io.execute {
            val der = try {
                Mobile.certificateDER(filesDir.absolutePath)
            } catch (t: Throwable) {
                null
            }
            val fingerprint = try {
                Mobile.certificateFingerprint(filesDir.absolutePath)
            } catch (t: Throwable) {
                null
            }
            val installed = der != null && Certificates.isInstalled(der)
            val description = der?.let { Certificates.describe(it) }
            runOnUiThread {
                caDer = der
                caName = description?.commonName
                binding.certStatus.setText(
                    when {
                        der == null -> R.string.cert_failed
                        installed -> R.string.cert_installed
                        else -> R.string.cert_not_installed
                    }
                )
                binding.certName.text = description?.let { getString(R.string.cert_name, it.commonName) }.orEmpty()
                binding.certExpiry.text = description?.let { getString(R.string.cert_expires, it.expires) }.orEmpty()
                binding.certFingerprint.text = fingerprint?.let { getString(R.string.cert_fingerprint, it) }.orEmpty()
                binding.installCertButton.isEnabled = der != null
                binding.saveCertButton.isEnabled = der != null
                binding.removeCertButton.isEnabled = der != null
            }
        }
    }

    private fun installCertificate() {
        val der = caDer
        if (der == null) {
            toast(getString(R.string.cert_failed))
            return
        }
        val intent = try {
            KeyChain.createInstallIntent().apply {
                putExtra(KeyChain.EXTRA_CERTIFICATE, der)
                putExtra(KeyChain.EXTRA_NAME, getString(R.string.ca_name))
            }
        } catch (t: Throwable) {
            null
        }
        if (intent != null && intent.resolveActivity(packageManager) != null) {
            try {
                installCertLauncher.launch(intent)
                return
            } catch (t: Throwable) {
                // Fall through to the file-based flow.
            }
        }
        saveCertificate()
    }

    private fun saveCertificate() {
        val intent = Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
            addCategory(Intent.CATEGORY_OPENABLE)
            type = "application/x-x509-ca-cert"
            putExtra(Intent.EXTRA_TITLE, "brave-origin-ca.crt")
        }
        try {
            saveCertLauncher.launch(intent)
        } catch (t: Throwable) {
            showManualInstallDialog(getString(R.string.cert_no_saver))
        }
    }

    private fun showManualInstallDialog(prefix: String) {
        val message = prefix + "\n\n" + getString(R.string.cert_manual_steps)
        MaterialAlertDialogBuilder(this)
            .setTitle(R.string.cert_manual_title)
            .setMessage(message)
            .setPositiveButton(R.string.open_security_settings) { _, _ -> openSecuritySettings() }
            .setNegativeButton(android.R.string.cancel, null)
            .show()
    }

    private fun showRemoveCertificateDialog() {
        val name = caName ?: getString(R.string.ca_name)
        MaterialAlertDialogBuilder(this)
            .setTitle(R.string.cert_remove_title)
            .setMessage(getString(R.string.cert_remove_message, name))
            .setPositiveButton(R.string.cert_remove_open_settings) { _, _ -> openCredentialSettings() }
            .setNegativeButton(android.R.string.cancel, null)
            .show()
    }

    private fun openCredentialSettings() {
        // com.android.settings.TRUSTED_CREDENTIALS_USER opens the User tab of
        // Trusted credentials on AOSP; OEM builds fall back to the security
        // dashboard.
        val candidates = listOf(
            Intent("com.android.settings.TRUSTED_CREDENTIALS_USER").addCategory(Intent.CATEGORY_DEFAULT),
            Intent("com.android.settings.TRUSTED_CREDENTIALS").addCategory(Intent.CATEGORY_DEFAULT),
            Intent(Settings.ACTION_SECURITY_SETTINGS),
            Intent(Settings.ACTION_SETTINGS),
        )
        for (intent in candidates) {
            try {
                startActivity(intent)
                return
            } catch (t: Throwable) {
                // Try the next candidate.
            }
        }
        toast(getString(R.string.cert_remove_unavailable))
    }

    private fun openSecuritySettings() {
        for (intent in listOf(Intent(Settings.ACTION_SECURITY_SETTINGS), Intent(Settings.ACTION_SETTINGS))) {
            try {
                startActivity(intent)
                return
            } catch (t: Throwable) {
                // Try the next candidate.
            }
        }
        toast(getString(R.string.cert_no_saver))
    }

    private fun syncSwitch(checked: Boolean) {
        if (binding.vpnSwitch.isChecked == checked) return
        syncingSwitch = true
        binding.vpnSwitch.isChecked = checked
        syncingSwitch = false
    }

    private fun toast(message: String) {
        Toast.makeText(this, message, Toast.LENGTH_LONG).show()
    }

    private fun toPem(der: ByteArray): ByteArray {
        val body = Base64.encodeToString(der, Base64.NO_WRAP)
        return buildString {
            append("-----BEGIN CERTIFICATE-----\n")
            body.chunked(64).forEach { append(it).append('\n') }
            append("-----END CERTIFICATE-----\n")
        }.toByteArray(Charsets.US_ASCII)
    }

    private companion object {
        const val PREFS = "proxy"
        const val KEY_ORDER_ID = "order_id"
        const val DEFAULT_ORDER_ID = "TuiBrave-123"
        val ORDER_ID = Regex("^[A-Za-z0-9._~-]+$")
    }
}
