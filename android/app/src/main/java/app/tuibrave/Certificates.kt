package app.tuibrave

import java.io.ByteArrayInputStream
import java.security.KeyStore
import java.security.cert.CertificateFactory
import java.security.cert.X509Certificate
import java.text.SimpleDateFormat
import java.util.Locale

object Certificates {

    data class Description(
        val commonName: String,
        val expires: String,
    )

    /**
     * Parses the CA certificate for display. Returns null when the bytes are
     * not a certificate.
     */
    fun describe(der: ByteArray): Description? = try {
        val certificate = CertificateFactory.getInstance("X.509")
            .generateCertificate(ByteArrayInputStream(der)) as X509Certificate
        Description(
            commonName = commonName(certificate.subjectX500Principal.name),
            expires = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(certificate.notAfter),
        )
    } catch (t: Throwable) {
        null
    }

    /**
     * Returns true when the exact CA certificate is present in Android's
     * trusted credential store (system or user).
     */
    fun isInstalled(der: ByteArray): Boolean = try {
        val keyStore = KeyStore.getInstance("AndroidCAStore")
        keyStore.load(null, null)
        keyStore.aliases().toList().any { alias ->
            val certificate = keyStore.getCertificate(alias) as? X509Certificate
            certificate != null && certificate.encoded.contentEquals(der)
        }
    } catch (t: Throwable) {
        false
    }

    private fun commonName(subject: String): String =
        subject.split(',')
            .asSequence()
            .map { it.trim() }
            .firstOrNull { it.startsWith("CN=", ignoreCase = true) }
            ?.substring(3)
            ?.replace("\\,", ",")
            ?: subject
}
