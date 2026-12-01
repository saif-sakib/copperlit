package com.copperlit.app.sync

import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URI
import java.net.URL
import java.net.URLDecoder
import java.nio.charset.StandardCharsets
import java.util.Locale

data class LanLiveProbe(
    val dataVersion: String,
    val timerRev: Long,
    val timerRunning: Boolean,
)

data class LanSyncOutcome(
    val changed: Boolean,
    val timerUpdated: Boolean,
    val summary: String,
)

/**
 * Bidirectional instant LAN / Tailscale sync client with full-snapshot merge (/api/sync/snapshot)
 * and fallback compatibility for older Desktop binaries (/api/sync/push + /api/state).
 */
class LanClient(private val db: CopperlitDb) {

    fun getUrl(): String = db.getMeta("lan_url")
    fun getToken(): String = db.getMeta("lan_token")
    fun isConfigured(): Boolean = getUrl().startsWith("http") && getToken().isNotBlank()

    fun getAutoSyncEnabled(): Boolean = db.getMeta("lan_auto_sync") != "0"
    fun setAutoSyncEnabled(enabled: Boolean) {
        db.setMeta("lan_auto_sync", if (enabled) "1" else "0")
    }

    fun saveConfig(url: String, token: String) {
        val cleanUrl = url.trim().trimEnd('/')
        db.setMeta("lan_url", cleanUrl)
        db.setMeta("lan_token", token.trim().uppercase(Locale.US))
    }

    fun clearConfig() {
        db.deleteMeta("lan_url")
        db.deleteMeta("lan_token")
    }

    suspend fun probeLive(): LanLiveProbe? = withContext(Dispatchers.IO) {
        val baseUrl = getUrl().trim().trimEnd('/')
        val token = getToken().trim()
        if (!baseUrl.startsWith("http://") && !baseUrl.startsWith("https://")) return@withContext null
        if (token.isEmpty()) return@withContext null

        val conn = try {
            (URL("$baseUrl/api/live").openConnection() as HttpURLConnection).apply {
                requestMethod = "GET"
                connectTimeout = 2000
                readTimeout = 2000
                setRequestProperty("X-Copperlit-Token", token)
                setRequestProperty("Accept", "application/json")
            }
        } catch (_: Exception) {
            return@withContext null
        }

        try {
            if (conn.responseCode !in 200..299) return@withContext null
            val raw = conn.inputStream?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() } ?: return@withContext null
            val obj = JSONObject(raw)
            val dataVersion = obj.optString("dataVersion", "")
            val timerRev = obj.optJSONObject("timerState")?.optLong("rev", 0L) ?: 0L
            val running = obj.optJSONObject("timerSnapshot")?.optBoolean("running", false) ?: false
            LanLiveProbe(dataVersion, timerRev, running)
        } catch (_: Exception) {
            null
        } finally {
            conn.disconnect()
        }
    }

    suspend fun syncWithPc(onClockOffsetMs: ((Long) -> Unit)? = null): LanSyncOutcome = withContext(Dispatchers.IO) {
        val baseUrl = getUrl().trim().trimEnd('/')
        val token = getToken().trim()
        require(baseUrl.startsWith("http://") || baseUrl.startsWith("https://")) {
            "Enter PC LAN URL (e.g. http://192.168.1.10:18421)"
        }
        require(token.isNotEmpty()) { "Enter 12-character PC pairing token" }

        val local = db.buildLocalSnapshot()
        val fullPayload = SyncJson.encodeSnapshot(local)
        val snapResp = callRaw("POST", "$baseUrl/api/sync/snapshot", token, fullPayload)
        if (snapResp.code == 200) {
            val obj = JSONObject(snapResp.body)
            val serverNow = obj.optLong("serverNowMs", 0L)
            if (serverNow > 0L) {
                val offset = serverNow - System.currentTimeMillis()
                onClockOffsetMs?.invoke(if (kotlin.math.abs(offset) >= 1500L) offset else 0L)
            }
            val serverSnap = obj.optJSONObject("snapshot")?.let {
                SyncMerge.normalizeSnapshot(SyncJson.decodeSnapshot(it.toString()))
            }
            if (serverSnap != null) {
                val (merged, changes) = SyncMerge.mergeSnapshots(
                    local,
                    serverSnap,
                    serverNow.takeIf { it > 0L } ?: System.currentTimeMillis(),
                )
                val changed = !SyncMerge.snapshotsEquivalent(local, merged)
                if (changed) {
                    db.applyMergedSnapshot(merged)
                }
                val summary = obj.optJSONObject("result")?.optString("summary", "")?.ifBlank { null }
                    ?: "LAN synced (${merged.problems.size} problems)"
                return@withContext LanSyncOutcome(changed, changes.adoptedTimer, summary)
            }
        }
        if (snapResp.code != 404) {
            throw IllegalStateException(parseErrorMessage(snapResp.code, snapResp.body))
        }

        // Fallback for older Desktop binaries lacking /api/sync/snapshot
        val deletedIds = local.tombstones.filter { it.entityType == "session" }.map { it.entityKey }
        val pushBody = JSONObject().apply {
            put("topics", JSONArray().apply { local.studyTopics.forEach { put(SyncJson.encodeTopic(it)) } })
            put("sessions", JSONArray().apply { local.studySessions.forEach { put(SyncJson.encodeSession(it)) } })
            put("deletedSessionClientIds", JSONArray(deletedIds))
        }.toString()

        val pushedRaw = callJson("POST", "$baseUrl/api/sync/push", token, pushBody)
        val pushedObj = JSONObject(pushedRaw)
        val stateObj = pushedObj.optJSONObject("state")
            ?: JSONObject(callJson("GET", "$baseUrl/api/state", token, null))

        val remoteSnap = SyncSnapshot(
            schemaVersion = SYNC_SCHEMA_VERSION,
            updatedAt = TimeFmt.formatUtc(System.currentTimeMillis()),
            updatedBy = "desktop-lan",
            timerState = stateObj.optJSONObject("timerState")?.let { SyncJson.decodeTimerState(it) },
            problems = stateObj.optJSONArray("problems")?.let { arr ->
                List(arr.length()) { i -> SyncJson.decodeProblem(arr.getJSONObject(i)) }
            } ?: emptyList(),
            studyTopics = stateObj.optJSONArray("studyTopics")?.let { arr ->
                List(arr.length()) { i -> SyncJson.decodeTopic(arr.getJSONObject(i)) }
            } ?: emptyList(),
            studySessions = stateObj.optJSONObject("stats")?.optJSONArray("recentSessions")?.let { arr ->
                List(arr.length()) { i -> SyncJson.decodeSession(arr.getJSONObject(i)) }
            } ?: emptyList(),
            tombstones = stateObj.optJSONArray("sessionTombstones")?.let { arr ->
                List(arr.length()) { i -> SyncJson.decodeTombstone(arr.getJSONObject(i)) }
            } ?: emptyList(),
        )
        val (merged, changes) = SyncMerge.mergeSnapshots(local, remoteSnap, System.currentTimeMillis())
        val changed = !SyncMerge.snapshotsEquivalent(local, merged)
        if (changed) {
            db.applyMergedSnapshot(merged)
        }
        val appSess = pushedObj.optInt("appliedSessions", 0)
        val appTop = pushedObj.optInt("appliedTopics", 0)
        LanSyncOutcome(
            changed = changed,
            timerUpdated = changes.adoptedTimer,
            summary = "LAN synced (+$appSess sessions, +$appTop topics · ${merged.problems.size} problems)",
        )
    }

    private data class RawHttpResp(val code: Int, val body: String)

    private fun callJson(method: String, urlStr: String, token: String, body: String?): String {
        val resp = callRaw(method, urlStr, token, body)
        if (resp.code !in 200..299) {
            throw IllegalStateException(parseErrorMessage(resp.code, resp.body))
        }
        return resp.body
    }

    private fun parseErrorMessage(code: Int, body: String): String = try {
        JSONObject(body).optString("error", "LAN HTTP $code")
    } catch (_: Exception) {
        "LAN error ($code)"
    }

    private fun callRaw(method: String, urlStr: String, token: String, body: String?): RawHttpResp {
        val conn = (URL(urlStr).openConnection() as HttpURLConnection).apply {
            requestMethod = method
            connectTimeout = 5000
            readTimeout = 10000
            setRequestProperty("X-Copperlit-Token", token)
            setRequestProperty("Accept", "application/json")
            if (body != null) {
                setRequestProperty("Content-Type", "application/json; charset=utf-8")
                doOutput = true
            }
        }
        try {
            if (body != null) {
                conn.outputStream.use { it.write(body.toByteArray(StandardCharsets.UTF_8)) }
            }
            val code = conn.responseCode
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val text = stream?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() } ?: ""
            return RawHttpResp(code, text)
        } finally {
            conn.disconnect()
        }
    }

    companion object {
        fun parsePairInput(raw: String): Pair<String, String>? {
            val s = raw.trim()
            if (s.isEmpty()) return null
            val withScheme = if (s.startsWith("http://") || s.startsWith("https://")) s else "http://$s"
            return try {
                val uri = URI(withScheme)
                val host = uri.host ?: return null
                val portPart = if (uri.port > 0) ":${uri.port}" else ""
                val scheme = uri.scheme ?: "http"
                val baseUrl = "$scheme://$host$portPart"
                var token = ""
                val query = uri.rawQuery ?: ""
                for (pair in query.split("&")) {
                    val eq = pair.indexOf('=')
                    if (eq <= 0) continue
                    val k = URLDecoder.decode(pair.substring(0, eq), "UTF-8")
                    if (k == "token") {
                        token = URLDecoder.decode(pair.substring(eq + 1), "UTF-8").trim().uppercase(Locale.US)
                    }
                }
                baseUrl to token
            } catch (_: Exception) {
                null
            }
        }
    }
}
