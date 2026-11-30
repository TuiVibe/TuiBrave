package app.tuibrave

import android.content.Context
import android.content.Intent
import android.net.VpnService
import android.os.ParcelFileDescriptor
import mobile.Engine
import mobile.Mobile
import java.util.concurrent.Executors

/**
 * Runs the on-device proxy and forwards the VPN interface to its SOCKS5
 * listener. The application excludes itself from the tunnel, so the proxy's
 * upstream sockets use the regular network.
 */
class ProxyVpnService : VpnService() {

    private val io = Executors.newSingleThreadExecutor()
    private var tun: ParcelFileDescriptor? = null

    @Volatile
    private var stopRequested = false

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        when (intent?.action) {
            ACTION_STOP -> {
                shutdown(getString(R.string.status_off))
                return START_NOT_STICKY
            }
            ACTION_START -> {
                if (state == STATE_OFF) {
                    val orderId = intent.getStringExtra(EXTRA_ORDER_ID).orEmpty()
                    val mobileWeb = intent.getBooleanExtra(EXTRA_MOBILE_WEB, true)
                    startVpn(orderId, mobileWeb)
                }
                return START_NOT_STICKY
            }
        }
        return START_NOT_STICKY
    }

    private fun startVpn(orderId: String, mobileWeb: Boolean) {
        setState(STATE_STARTING)
        stopRequested = false
        status = getString(R.string.status_starting)
        lastError = null
        io.execute {
            var engine: Engine? = null
            var rawFd = -1
            try {
                val started = Mobile.start(filesDir.absolutePath, orderId, mobileWeb, false)
                engine = started
                val builder = Builder()
                    .setSession(getString(R.string.app_name))
                    .setMtu(MTU)
                    .addAddress(TUN_IPV4, 24)
                    .addAddress(TUN_IPV6, 128)
                    .addRoute("0.0.0.0", 0)
                    .addRoute("::", 0)
                    .addDnsServer("1.1.1.1")
                    .addDnsServer("8.8.8.8")
                    .setBlocking(true)
                try {
                    builder.addDisallowedApplication(packageName)
                } catch (t: Throwable) {
                    throw IllegalStateException(getString(R.string.error_self_exclude), t)
                }
                val descriptor = builder.establish()
                    ?: throw IllegalStateException(getString(R.string.error_establish))
                tun = descriptor
                rawFd = descriptor.detachFd()
                Mobile.startTunnel(rawFd.toLong(), started.socksAddress(), MTU.toLong())
                rawFd = -1

                if (stopRequested) {
                    teardown()
                    setState(STATE_OFF)
                    return@execute
                }
                currentEngine = started
                setState(STATE_ON)
                status = getString(R.string.status_on, started.socksAddress())
            } catch (t: Throwable) {
                if (rawFd >= 0) {
                    try {
                        ParcelFileDescriptor.adoptFd(rawFd).close()
                    } catch (_: Throwable) {
                        // Already closed.
                    }
                }
                try {
                    engine?.stop()
                } catch (_: Throwable) {
                    // Ignore teardown failures.
                }
                teardown()
                setState(STATE_OFF)
                lastError = t.message ?: t.javaClass.simpleName
                status = getString(R.string.status_error, lastError.orEmpty())
                stopSelf()
            } finally {
                // Nothing else to release here.
            }
        }
    }

    private fun shutdown(newStatus: String) {
        stopRequested = true
        setState(STATE_STOPPING)
        status = newStatus
        io.execute {
            teardown()
            setState(STATE_OFF)
            stopSelf()
        }
    }

    private fun teardown() {
        try {
            Mobile.stopTunnel()
        } catch (_: Throwable) {
            // Ignore teardown failures.
        }
        try {
            currentEngine?.stop()
        } catch (_: Throwable) {
            // Ignore teardown failures.
        }
        currentEngine = null
        try {
            tun?.close()
        } catch (_: Throwable) {
            // Already closed.
        }
        tun = null
    }

    override fun onRevoke() {
        shutdown(getString(R.string.status_revoked))
        super.onRevoke()
    }

    override fun onDestroy() {
        setState(STATE_OFF)
        io.execute { teardown() }
        io.shutdown()
        super.onDestroy()
    }

    companion object {
        private const val MTU = 1500
        private const val TUN_IPV4 = "10.111.222.1"
        private const val TUN_IPV6 = "fd00:1:fd00:1:fd00:1:fd00:1"

        const val ACTION_START = "app.tuibrave.action.START"
        const val ACTION_STOP = "app.tuibrave.action.STOP"
        const val EXTRA_ORDER_ID = "order_id"
        const val EXTRA_MOBILE_WEB = "mobile_web"

        const val STATE_OFF = 0
        const val STATE_STARTING = 1
        const val STATE_ON = 2
        const val STATE_STOPPING = 3

        @Volatile
        var state = STATE_OFF
            private set

        @Volatile
        var stateSeq = 0
            private set

        @Volatile
        var status: String = ""
            private set

        @Volatile
        var lastError: String? = null
            private set

        @Volatile
        private var currentEngine: Engine? = null

        @Synchronized
        private fun setState(newState: Int) {
            state = newState
            stateSeq++
        }

        fun start(context: Context, orderId: String, mobileWeb: Boolean) {
            val intent = Intent(context, ProxyVpnService::class.java).apply {
                action = ACTION_START
                putExtra(EXTRA_ORDER_ID, orderId)
                putExtra(EXTRA_MOBILE_WEB, mobileWeb)
            }
            context.startService(intent)
        }

        fun stop(context: Context) {
            val intent = Intent(context, ProxyVpnService::class.java).apply {
                action = ACTION_STOP
            }
            context.startService(intent)
        }

        fun snapshotLogs(): String = try {
            currentEngine?.logs().orEmpty()
        } catch (t: Throwable) {
            ""
        }
    }
}
