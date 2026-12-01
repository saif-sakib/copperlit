package com.copperlit.app.sync

import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.browser.customtabs.CustomTabsIntent
import com.copperlit.app.BuildConfig
import com.google.android.gms.auth.GoogleAuthUtil
import com.google.android.gms.auth.api.identity.AuthorizationRequest
import com.google.android.gms.auth.api.identity.Identity
import com.google.android.gms.common.api.Scope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.BufferedReader
import java.io.InputStreamReader
import java.io.OutputStreamWriter
import java.net.HttpURLConnection
import java.net.InetAddress
import java.net.ServerSocket
import java.net.SocketTimeoutException
import java.net.URL
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.Base64
import java.util.concurrent.TimeUnit
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

sealed class PlayAuthOutcome {
    data class Token(val accessToken: String) : PlayAuthOutcome()
    data class NeedsConsent(val pendingIntent: PendingIntent) : PlayAuthOutcome()
}

data class StoredDriveAuth(
    val authMode: String = GoogleAuth.AUTH_MODE_PLAY_SERVICES,
    val accessToken: String = "",
    val refreshToken: String = "",
    val expiryMs: Long = 0L,
    val email: String = "",
    val clientId: String = "",
    val clientSecret: String = "",
    val driveFileId: String = "",
    val lastChecksum: String = "",
    val lastSyncAt: String = "",
    val lastSyncSummary: String = "",
    val lastError: String = "",
) {
    val isConnected: Boolean
        get() = driveFileId.isNotEmpty() &&
            (authMode == GoogleAuth.AUTH_MODE_PLAY_SERVICES || accessToken.isNotEmpty() || refreshToken.isNotEmpty())
}

class GoogleAuth(context: Context) {
    private val appContext = context.applicationContext
    private val prefs = appContext.getSharedPreferences("copperlit_cloud", Context.MODE_PRIVATE)

    companion object {
        const val AUTH_MODE_PLAY_SERVICES = "play_services"
        const val AUTH_MODE_CUSTOM_OAUTH = "custom_oauth"
        const val DRIVE_SCOPE = "https://www.googleapis.com/auth/drive.appdata"
        private const val AUTH_URL = "https://accounts.google.com/o/oauth2/v2/auth"
        private const val TOKEN_URL = "https://oauth2.googleapis.com/token"
        private const val KEY_MODE = "gdrive_auth_mode"
        private const val KEY_ACCESS = "gdrive_access_token"
        private const val KEY_REFRESH = "gdrive_refresh_token"
        private const val KEY_EXPIRY = "gdrive_expiry_ms"
        private const val KEY_EMAIL = "gdrive_email"
        private const val KEY_CID = "gdrive_client_id"
        private const val KEY_CSEC = "gdrive_client_secret"
        private const val KEY_FILE_ID = "gdrive_file_id"
        private const val KEY_CSUM = "gdrive_checksum"
        private const val KEY_SYNC_AT = "gdrive_last_sync_at"
        private const val KEY_SYNC_SUM = "gdrive_last_sync_summary"
        private const val KEY_SYNC_ERR = "gdrive_last_sync_error"

        fun hasBuiltinCredentials(): Boolean = BuildConfig.GOOGLE_CLIENT_ID.isNotBlank()

        fun resolveCredentials(inputId: String, inputSecret: String, savedId: String, savedSecret: String): Pair<String, String> {
            val id = inputId.trim()
            val sec = inputSecret.trim()
            val sId = savedId.trim()
            val sSec = savedSecret.trim()
            return when {
                id.isNotEmpty() -> id to (sec.ifEmpty { if (id == sId) sSec else "" })
                sId.isNotEmpty() -> sId to sec.ifEmpty { sSec }
                else -> {
                    val bId = BuildConfig.GOOGLE_CLIENT_ID.trim()
                    val bSec = BuildConfig.GOOGLE_CLIENT_SECRET.trim()
                    bId to sec.ifEmpty { if (bId.isNotEmpty()) bSec else "" }
                }
            }
        }
    }

    @Synchronized
    fun load(): StoredDriveAuth = StoredDriveAuth(
        authMode = prefs.getString(KEY_MODE, AUTH_MODE_PLAY_SERVICES) ?: AUTH_MODE_PLAY_SERVICES,
        accessToken = prefs.getString(KEY_ACCESS, "") ?: "",
        refreshToken = prefs.getString(KEY_REFRESH, "") ?: "",
        expiryMs = prefs.getLong(KEY_EXPIRY, 0L),
        email = prefs.getString(KEY_EMAIL, "") ?: "",
        clientId = prefs.getString(KEY_CID, "") ?: "",
        clientSecret = prefs.getString(KEY_CSEC, "") ?: "",
        driveFileId = prefs.getString(KEY_FILE_ID, "") ?: "",
        lastChecksum = prefs.getString(KEY_CSUM, "") ?: "",
        lastSyncAt = prefs.getString(KEY_SYNC_AT, "") ?: "",
        lastSyncSummary = prefs.getString(KEY_SYNC_SUM, "") ?: "",
        lastError = prefs.getString(KEY_SYNC_ERR, "") ?: "",
    )

    @Synchronized
    fun save(auth: StoredDriveAuth) {
        prefs.edit()
            .putString(KEY_MODE, auth.authMode)
            .putString(KEY_ACCESS, auth.accessToken)
            .putString(KEY_REFRESH, auth.refreshToken)
            .putLong(KEY_EXPIRY, auth.expiryMs)
            .putString(KEY_EMAIL, auth.email)
            .putString(KEY_CID, auth.clientId)
            .putString(KEY_CSEC, auth.clientSecret)
            .putString(KEY_FILE_ID, auth.driveFileId)
            .putString(KEY_CSUM, auth.lastChecksum)
            .putString(KEY_SYNC_AT, auth.lastSyncAt)
            .putString(KEY_SYNC_SUM, auth.lastSyncSummary)
            .putString(KEY_SYNC_ERR, auth.lastError)
            .apply()
    }

    @Synchronized
    fun clearSessionKeepClient() {
        prefs.edit()
            .remove(KEY_MODE)
            .remove(KEY_ACCESS)
            .remove(KEY_REFRESH)
            .remove(KEY_EXPIRY)
            .remove(KEY_EMAIL)
            .remove(KEY_FILE_ID)
            .remove(KEY_CSUM)
            .remove(KEY_SYNC_AT)
            .remove(KEY_SYNC_SUM)
            .remove(KEY_SYNC_ERR)
            .apply()
    }

    suspend fun requestPlayServicesAuthorization(context: Context = appContext): PlayAuthOutcome {
        val req = AuthorizationRequest.builder()
            .setRequestedScopes(listOf(Scope(DRIVE_SCOPE)))
            .build()
        val task = Identity.getAuthorizationClient(context).authorize(req)
        val res = suspendCancellableCoroutine { cont ->
            task.addOnSuccessListener { result -> cont.resume(result) }
            task.addOnFailureListener { err -> cont.resumeWithException(err) }
        }
        return if (res.hasResolution()) {
            val pi = res.pendingIntent ?: error("Google Play Services did not return a consent screen")
            PlayAuthOutcome.NeedsConsent(pi)
        } else {
            val tok = res.accessToken?.trim().orEmpty()
            require(tok.isNotEmpty()) { "Google authorization returned no access token" }
            PlayAuthOutcome.Token(tok)
        }
    }

    fun extractTokenFromIntent(context: Context, data: Intent?): String {
        val nonNull = data ?: throw IllegalStateException("Google authorization was cancelled")
        val res = Identity.getAuthorizationClient(context).getAuthorizationResultFromIntent(nonNull)
        val tok = res.accessToken?.trim().orEmpty()
        require(tok.isNotEmpty()) { "Google sign-in returned an empty access token" }
        return tok
    }

    suspend fun refreshPlayServicesToken(staleToken: String): String {
        if (staleToken.isNotBlank()) {
            withContext(Dispatchers.IO) {
                runCatching { GoogleAuthUtil.clearToken(appContext, staleToken) }
            }
        }
        return when (val outcome = requestPlayServicesAuthorization(appContext)) {
            is PlayAuthOutcome.Token -> outcome.accessToken
            is PlayAuthOutcome.NeedsConsent ->
                throw IllegalStateException("Google Drive permission needs re-approval — tap Sign in again.")
        }
    }

    suspend fun authorizeLoopback(
        activityContext: Context,
        clientId: String,
        clientSecret: String,
    ): StoredDriveAuth = withContext(Dispatchers.IO) {
        val cid = clientId.trim()
        val csec = clientSecret.trim()
        require(cid.isNotEmpty()) { "Google OAuth Client ID is required." }

        val rng = SecureRandom()
        val verifierBytes = ByteArray(32).also { rng.nextBytes(it) }
        val verifier = Base64.getUrlEncoder().withoutPadding().encodeToString(verifierBytes)
        val challengeBytes = MessageDigest.getInstance("SHA-256").digest(verifier.toByteArray(StandardCharsets.US_ASCII))
        val challenge = Base64.getUrlEncoder().withoutPadding().encodeToString(challengeBytes)
        val stateBytes = ByteArray(16).also { rng.nextBytes(it) }
        val state = stateBytes.joinToString("") { "%02x".format(it) }

        val server = ServerSocket(0, 4, InetAddress.getByName("127.0.0.1"))
        server.soTimeout = TimeUnit.MINUTES.toMillis(3).toInt()
        val redirectUri = "http://127.0.0.1:${server.localPort}/callback"

        val authUri = Uri.parse(AUTH_URL).buildUpon()
            .appendQueryParameter("client_id", cid)
            .appendQueryParameter("redirect_uri", redirectUri)
            .appendQueryParameter("response_type", "code")
            .appendQueryParameter("scope", DRIVE_SCOPE)
            .appendQueryParameter("code_challenge", challenge)
            .appendQueryParameter("code_challenge_method", "S256")
            .appendQueryParameter("state", state)
            .appendQueryParameter("access_type", "offline")
            .appendQueryParameter("prompt", "select_account consent")
            .build()

        withContext(Dispatchers.Main) {
            try {
                CustomTabsIntent.Builder().build().launchUrl(activityContext, authUri)
            } catch (_: Exception) {
                val intent = Intent(Intent.ACTION_VIEW, authUri).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                activityContext.startActivity(intent)
            }
        }

        val code = server.use { srv ->
            while (true) {
                val sock = try {
                    srv.accept()
                } catch (_: SocketTimeoutException) {
                    throw IllegalStateException("Google sign-in timed out. Please try again.")
                }
                sock.use { client ->
                    client.soTimeout = 5000
                    val reader = BufferedReader(InputStreamReader(client.getInputStream(), StandardCharsets.UTF_8))
                    val reqLine = reader.readLine() ?: ""
                    while (true) {
                        val hdr = reader.readLine() ?: break
                        if (hdr.isEmpty()) break
                    }
                    val path = reqLine.split(" ").getOrNull(1) ?: "/"
                    val uri = Uri.parse("http://localhost$path")
                    if (uri.path != "/callback") {
                        writeHtmlResponse(client.getOutputStream(), 404, false, "Waiting for OAuth callback...")
                        continue
                    }
                    val err = uri.getQueryParameter("error")
                    if (!err.isNullOrBlank()) {
                        writeHtmlResponse(client.getOutputStream(), 200, false, "Google sign-in was cancelled ($err). Switch back to Copperlit.")
                        throw IllegalStateException("Google sign-in cancelled ($err).")
                    }
                    val gotState = uri.getQueryParameter("state") ?: ""
                    if (gotState != state) {
                        writeHtmlResponse(client.getOutputStream(), 400, false, "OAuth state mismatch. Return to Copperlit and retry.")
                        throw IllegalStateException("OAuth state mismatch.")
                    }
                    val authCode = uri.getQueryParameter("code") ?: ""
                    if (authCode.isBlank()) {
                        writeHtmlResponse(client.getOutputStream(), 400, false, "Missing authorization code.")
                        throw IllegalStateException("Google returned an empty authorization code.")
                    }
                    writeHtmlResponse(client.getOutputStream(), 200, true, "Signed in! Switch back to Copperlit to finish syncing.")
                    return@use authCode
                }
            }
            @Suppress("UNREACHABLE_CODE") ""
        }

        exchangeTokenForm(
            mapOf(
                "client_id" to cid,
                "client_secret" to csec,
                "code" to code,
                "code_verifier" to verifier,
                "grant_type" to "authorization_code",
                "redirect_uri" to redirectUri,
            ),
            clientId = cid,
            clientSecret = csec,
            fallbackRefresh = "",
        )
    }

    suspend fun refreshToken(auth: StoredDriveAuth): StoredDriveAuth = withContext(Dispatchers.IO) {
        val (cid, csec) = resolveCredentials("", "", auth.clientId, auth.clientSecret)
        require(cid.isNotEmpty() && auth.refreshToken.isNotEmpty()) {
            "Google Drive session expired — please sign in again."
        }
        exchangeTokenForm(
            mapOf(
                "client_id" to cid,
                "client_secret" to csec,
                "refresh_token" to auth.refreshToken,
                "grant_type" to "refresh_token",
            ),
            clientId = cid,
            clientSecret = csec,
            fallbackRefresh = auth.refreshToken,
            existing = auth,
        )
    }

    private fun exchangeTokenForm(
        fields: Map<String, String>,
        clientId: String,
        clientSecret: String,
        fallbackRefresh: String,
        existing: StoredDriveAuth = StoredDriveAuth(),
    ): StoredDriveAuth {
        val encoded = fields.entries
            .filter { it.value.isNotEmpty() }
            .joinToString("&") { (k, v) ->
                "${URLEncoder.encode(k, "UTF-8")}=${URLEncoder.encode(v, "UTF-8")}"
            }
        val conn = (URL(TOKEN_URL).openConnection() as HttpURLConnection).apply {
            requestMethod = "POST"
            connectTimeout = 15000
            readTimeout = 20000
            doOutput = true
            setRequestProperty("Content-Type", "application/x-www-form-urlencoded")
            setRequestProperty("Accept", "application/json")
        }
        try {
            OutputStreamWriter(conn.outputStream, StandardCharsets.UTF_8).use { it.write(encoded) }
            val status = conn.responseCode
            val stream = if (status in 200..299) conn.inputStream else conn.errorStream
            val body = stream?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() } ?: ""
            val obj = try { JSONObject(body) } catch (_: Exception) { JSONObject() }
            val access = obj.optString("access_token", "").trim()
            if (status !in 200..299 || access.isEmpty()) {
                val msg = obj.optString("error_description").ifBlank {
                    obj.optString("error").ifBlank { "Google token error ($status)" }
                }
                throw GoogleApiException(status, msg)
            }
            val refresh = obj.optString("refresh_token", "").trim().ifEmpty { fallbackRefresh }
            val expiresIn = obj.optInt("expires_in", 3600).coerceAtLeast(60)
            return existing.copy(
                accessToken = access,
                refreshToken = refresh,
                expiryMs = System.currentTimeMillis() + expiresIn * 1000L,
                clientId = clientId,
                clientSecret = clientSecret,
            )
        } finally {
            conn.disconnect()
        }
    }

    private fun writeHtmlResponse(out: java.io.OutputStream, status: Int, ok: Boolean, msg: String) {
        val safeMsg = msg.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;")
        val title = if (ok) "Copperlit Connected" else "Copperlit Sign-In Issue"
        val border = if (ok) "#22c55e" else "#ef4444"
        val html = """<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>$title</title><style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0c1018;color:#eef2f7;font-family:system-ui,sans-serif;padding:18px}.card{max-width:400px;padding:24px;border-radius:14px;background:#131924;border:1px solid $border;text-align:center}h2{margin:0 0 8px;font-size:19px}p{margin:0;color:#9aa7b8;font-size:14px;line-height:1.5}</style></head><body><div class="card"><h2>$title</h2><p>$safeMsg</p></div></body></html>"""
        val bytes = html.toByteArray(StandardCharsets.UTF_8)
        val hdr = "HTTP/1.1 $status OK\r\nContent-Type: text/html; charset=utf-8\r\nContent-Length: ${bytes.size}\r\nConnection: close\r\n\r\n"
        out.write(hdr.toByteArray(StandardCharsets.US_ASCII))
        out.write(bytes)
        out.flush()
    }
}

class GoogleApiException(val statusCode: Int, message: String) : Exception(message)
