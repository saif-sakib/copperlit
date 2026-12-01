package com.copperlit.app.sync

import com.copperlit.app.model.DRIVE_SYNC_FILENAME
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.util.UUID

data class DriveFileRef(val id: String, val md5Checksum: String)

data class DriveFetchResult(
    val content: String?,
    val checksum: String,
    val notModified: Boolean,
)

class GoogleDriveClient(
    private val apiBase: String = "https://www.googleapis.com/drive/v3",
    private val uploadBase: String = "https://www.googleapis.com/upload/drive/v3",
    var onServerDateMs: ((Long) -> Unit)? = null,
) {
    suspend fun fetchAccountEmail(accessToken: String): String = withContext(Dispatchers.IO) {
        val url = "$apiBase/about?fields=${enc("user(emailAddress,displayName)")}"
        val raw = request("GET", url, accessToken, null, null)
        val obj = JSONObject(raw)
        obj.optJSONObject("user")?.optString("emailAddress", "")?.trim() ?: ""
    }

    suspend fun findSyncFile(accessToken: String): DriveFileRef? = withContext(Dispatchers.IO) {
        val q = "name = '$DRIVE_SYNC_FILENAME' and trashed = false"
        val url = "$apiBase/files?spaces=appDataFolder&q=${enc(q)}&fields=${enc("files(id,name,modifiedTime,md5Checksum)")}&orderBy=${enc("modifiedTime desc")}&pageSize=5"
        val raw = request("GET", url, accessToken, null, null)
        val arr = JSONObject(raw).optJSONArray("files") ?: return@withContext null
        if (arr.length() == 0) return@withContext null
        val first = arr.getJSONObject(0)
        val id = first.optString("id", "").trim()
        if (id.isEmpty()) return@withContext null
        DriveFileRef(id, first.optString("md5Checksum", "").trim())
    }

    suspend fun createSyncFile(accessToken: String, jsonContent: String): DriveFileRef = withContext(Dispatchers.IO) {
        val boundary = "copperlit_${UUID.randomUUID().toString().replace("-", "")}"
        val metaJson = JSONObject().apply {
            put("name", DRIVE_SYNC_FILENAME)
            put("parents", org.json.JSONArray().put("appDataFolder"))
        }.toString()

        val body = ByteArrayOutputStream().apply {
            write("--$boundary\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n".toByteArray(StandardCharsets.UTF_8))
            write(metaJson.toByteArray(StandardCharsets.UTF_8))
            write("\r\n--$boundary\r\nContent-Type: application/json; charset=UTF-8\r\n\r\n".toByteArray(StandardCharsets.UTF_8))
            write(jsonContent.toByteArray(StandardCharsets.UTF_8))
            write("\r\n--$boundary--\r\n".toByteArray(StandardCharsets.UTF_8))
        }.toByteArray()

        val url = "$uploadBase/files?uploadType=multipart&fields=${enc("id,modifiedTime,md5Checksum")}"
        val raw = request("POST", url, accessToken, "multipart/related; boundary=$boundary", body)
        val obj = JSONObject(raw)
        val id = obj.optString("id", "").trim()
        require(id.isNotEmpty()) { "Google Drive created file without ID" }
        DriveFileRef(id, obj.optString("md5Checksum", "").trim())
    }

    suspend fun fetchFileConditional(
        accessToken: String,
        fileId: String,
        knownChecksum: String,
    ): DriveFetchResult = withContext(Dispatchers.IO) {
        val metaUrl = "$apiBase/files/${encPath(fileId)}?fields=${enc("id,md5Checksum,trashed")}"
        val metaRaw = request("GET", metaUrl, accessToken, null, null)
        val meta = JSONObject(metaRaw)
        if (meta.optBoolean("trashed", false)) {
            throw GoogleApiException(404, "Google Drive sync file was trashed")
        }
        val csum = meta.optString("md5Checksum", "").trim()
        if (knownChecksum.isNotBlank() && csum == knownChecksum.trim()) {
            return@withContext DriveFetchResult(null, csum, true)
        }
        val mediaUrl = "$apiBase/files/${encPath(fileId)}?alt=media"
        val content = request("GET", mediaUrl, accessToken, null, null)
        DriveFetchResult(content, csum, false)
    }

    suspend fun updateFile(accessToken: String, fileId: String, jsonContent: String): String = withContext(Dispatchers.IO) {
        val url = "$uploadBase/files/${encPath(fileId)}?uploadType=media&fields=${enc("id,modifiedTime,md5Checksum")}"
        val raw = request(
            "PATCH",
            url,
            accessToken,
            "application/json; charset=UTF-8",
            jsonContent.toByteArray(StandardCharsets.UTF_8),
        )
        JSONObject(raw).optString("md5Checksum", "").trim()
    }

    private fun request(
        method: String,
        urlStr: String,
        accessToken: String,
        contentType: String?,
        body: ByteArray?,
    ): String {
        val conn = (URL(urlStr).openConnection() as HttpURLConnection).apply {
            try {
                requestMethod = method
            } catch (e: java.net.ProtocolException) {
                if (method == "PATCH") {
                    requestMethod = "POST"
                    setRequestProperty("X-HTTP-Method-Override", "PATCH")
                } else {
                    throw e
                }
            }
            connectTimeout = 15000
            readTimeout = 20000
            setRequestProperty("Authorization", "Bearer ${accessToken.trim()}")
            setRequestProperty("Accept", "application/json")
            if (contentType != null) setRequestProperty("Content-Type", contentType)
            if (body != null) doOutput = true
        }
        try {
            if (body != null) {
                conn.outputStream.use { it.write(body) }
            }
            val code = conn.responseCode
            val dateMs = conn.date
            if (dateMs > 0L && code in 200..399) {
                onServerDateMs?.invoke(dateMs)
            }
            val stream = if (code in 200..299) conn.inputStream else conn.errorStream
            val text = stream?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() } ?: ""
            if (code !in 200..299) {
                val msg = try {
                    JSONObject(text).optJSONObject("error")?.optString("message")?.ifBlank { null }
                } catch (_: Exception) {
                    null
                } ?: when (code) {
                    401 -> "Google Drive session expired — reconnect"
                    404 -> "Google Drive sync file not found"
                    else -> "Google Drive error (HTTP $code)"
                }
                throw GoogleApiException(code, msg)
            }
            return text
        } finally {
            conn.disconnect()
        }
    }

    private fun enc(s: String): String = URLEncoder.encode(s, "UTF-8")
    private fun encPath(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")
}
