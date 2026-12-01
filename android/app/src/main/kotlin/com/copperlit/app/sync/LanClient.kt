package com.copperlit.app.sync

import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.nio.charset.StandardCharsets

/**
 * Lightweight optional LAN Live PC Remote sync over Wi-Fi or Tailscale.
 */
class LanClient(private val db: CopperlitDb) {

    fun getUrl(): String = db.getMeta("lan_url")
    fun getToken(): String = db.getMeta("lan_token")

    fun saveConfig(url: String, token: String) {
        val cleanUrl = url.trim().trimEnd('/')
        db.setMeta("lan_url", cleanUrl)
        db.setMeta("lan_token", token.trim().uppercase())
    }

    fun clearConfig() {
        db.deleteMeta("lan_url")
        db.deleteMeta("lan_token")
    }

    suspend fun syncWithPc(): String = withContext(Dispatchers.IO) {
        val baseUrl = getUrl().trim().trimEnd('/')
        val token = getToken().trim()
        require(baseUrl.startsWith("http://") || baseUrl.startsWith("https://")) {
            "Enter PC LAN URL (e.g. http://192.168.1.10:18421)"
        }
        require(token.isNotEmpty()) { "Enter 12-character PC pairing token" }

        // 1. Push any local sessions/topics/statuses that might have been recorded offline
        val local = db.buildLocalSnapshot()
        val deletedIds = local.tombstones.filter { it.entityType == "session" }.map { it.entityKey }
        val pushBody = JSONObject().apply {
            put("topics", JSONArray().apply { local.studyTopics.forEach { put(SyncJson.encodeTopic(it)) } })
            put("sessions", JSONArray().apply { local.studySessions.forEach { put(SyncJson.encodeSession(it)) } })
            put("deletedSessionClientIds", JSONArray(deletedIds))
        }.toString()

        val pushedRaw = callJson("POST", "$baseUrl/api/sync/push", token, pushBody)
        val pushedObj = JSONObject(pushedRaw)
        val stateObj = pushedObj.optJSONObject("state") ?: JSONObject(callJson("GET", "$baseUrl/api/state", token, null))

        // 2. Convert /api/state payload into remote SyncSnapshot & merge deterministically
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
        val (merged, _) = SyncMerge.mergeSnapshots(local, remoteSnap, System.currentTimeMillis())
        db.applyMergedSnapshot(merged)

        val appSess = pushedObj.optInt("appliedSessions", 0)
        val appTop = pushedObj.optInt("appliedTopics", 0)
        "LAN synced (+${appSess} sessions, +${appTop} topics pushed · ${merged.problems.size} problems)"
    }

    private fun callJson(method: String, urlStr: String, token: String, body: String?): String {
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
            if (code !in 200..299) {
                val msg = try {
                    JSONObject(text).optString("error", "LAN HTTP $code")
                } catch (_: Exception) {
                    "LAN error ($code)"
                }
                throw IllegalStateException(msg)
            }
            return text
        } finally {
            conn.disconnect()
        }
    }
}
