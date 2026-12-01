package com.copperlit.app.cf

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder
import java.nio.charset.StandardCharsets
import java.util.Locale

data class CfContest(
    val id: Int,
    val name: String,
    val type: String,
    val phase: String,
    val durationSeconds: Long,
    val startTimeSeconds: Long,
)

data class CfProblem(
    val contestId: Int,
    val index: String,
    val name: String,
    val type: String,
    val rating: Int,
    val tags: List<String>,
)

data class CfSubmission(
    val id: Long,
    val contestId: Int,
    val creationTimeSeconds: Long,
    val problem: CfProblem,
    val verdict: String,
)

/**
 * Pure-Kotlin Codeforces public API client matching desktop/internal/codeforces/client.go.
 */
class CodeforcesClient(
    private val baseUrl: String = "https://codeforces.com",
    private val minIntervalMs: Long = 2000L,
) {
    private val reqLock = Any()
    private var nextRequestAtMs = 0L

    private val catalogLock = Any()
    private var cachedContests: List<CfContest> = emptyList()
    private var contestsUntilMs = 0L
    private var cachedProblems: List<CfProblem> = emptyList()
    private var problemsUntilMs = 0L

    private fun waitTurn() {
        if (minIntervalMs <= 0L) return
        synchronized(reqLock) {
            val now = System.currentTimeMillis()
            val wait = nextRequestAtMs - now
            if (wait > 0L) {
                try {
                    Thread.sleep(wait)
                } catch (_: InterruptedException) {
                }
            }
            nextRequestAtMs = System.currentTimeMillis() + minIntervalMs
        }
    }

    private fun getResultJson(path: String): Any? {
        var lastErr = "unknown response"
        val cleanBase = baseUrl.trimEnd('/')
        for (attempt in 0 until 3) {
            waitTurn()
            val conn = try {
                (URL(cleanBase + path).openConnection() as HttpURLConnection).apply {
                    requestMethod = "GET"
                    connectTimeout = 15000
                    readTimeout = 25000
                    setRequestProperty("User-Agent", "Copperlit/1.0")
                    setRequestProperty("Accept", "application/json")
                }
            } catch (e: Exception) {
                lastErr = "network: ${e.message ?: "connection failed"}"
                continue
            }

            try {
                val status = conn.responseCode
                val stream = if (status in 200..299) conn.inputStream else conn.errorStream
                val raw = stream?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() } ?: ""
                val env = try {
                    JSONObject(raw)
                } catch (_: Exception) {
                    if (status == 200) throw IllegalStateException("Invalid Codeforces JSON response")
                    null
                }
                val cfStatus = env?.optString("status", "") ?: ""
                if (status == 200 && cfStatus == "OK") {
                    return env?.opt("result")
                }
                lastErr = env?.optString("comment", "")?.ifBlank { "HTTP $status" } ?: "HTTP $status"
                val lower = lastErr.lowercase(Locale.US)
                if (status != 429 && status < 500 &&
                    !lower.contains("limit exceeded") && !lower.contains("temporarily")
                ) {
                    break
                }
            } catch (e: Exception) {
                lastErr = e.message ?: "network error"
            } finally {
                conn.disconnect()
            }
        }
        throw IllegalStateException("Codeforces API: $lastErr")
    }

    suspend fun getContests(): List<CfContest> = withContext(Dispatchers.IO) {
        synchronized(catalogLock) {
            if (System.currentTimeMillis() < contestsUntilMs && cachedContests.isNotEmpty()) {
                return@withContext cachedContests
            }
        }
        val arr = getResultJson("/api/contest.list") as? JSONArray
            ?: throw IllegalStateException("Codeforces returned no contest catalog")
        val out = ArrayList<CfContest>(arr.length())
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            out.add(
                CfContest(
                    id = o.optInt("id", 0),
                    name = o.optString("name", ""),
                    type = o.optString("type", ""),
                    phase = o.optString("phase", ""),
                    durationSeconds = o.optLong("durationSeconds", 0L),
                    startTimeSeconds = o.optLong("startTimeSeconds", 0L),
                ),
            )
        }
        synchronized(catalogLock) {
            cachedContests = out
            contestsUntilMs = System.currentTimeMillis() + 5 * 60_000L
        }
        out
    }

    suspend fun getProblemset(): List<CfProblem> = withContext(Dispatchers.IO) {
        synchronized(catalogLock) {
            if (System.currentTimeMillis() < problemsUntilMs && cachedProblems.isNotEmpty()) {
                return@withContext cachedProblems
            }
        }
        val obj = getResultJson("/api/problemset.problems") as? JSONObject
            ?: throw IllegalStateException("Codeforces returned no problem catalog")
        val arr = obj.optJSONArray("problems")
            ?: throw IllegalStateException("Codeforces returned no problem catalog")
        val out = ArrayList<CfProblem>(arr.length())
        for (i in 0 until arr.length()) {
            val o = arr.optJSONObject(i) ?: continue
            out.add(parseProblemJson(o))
        }
        synchronized(catalogLock) {
            cachedProblems = out
            problemsUntilMs = System.currentTimeMillis() + 5 * 60_000L
        }
        out
    }

    /**
     * Paginates user submissions (up to 100k). Returns true when history ended cleanly before limit.
     */
    suspend fun visitUserSubmissions(handle: String, visit: (CfSubmission) -> Unit): Boolean =
        withContext(Dispatchers.IO) {
            val pageSize = 5000
            val encHandle = URLEncoder.encode(handle.trim(), "UTF-8")
            var from = 1
            while (from <= 100000) {
                val arr = getResultJson("/api/user.status?handle=$encHandle&from=$from&count=$pageSize") as? JSONArray
                    ?: throw IllegalStateException("Codeforces returned no submission history")
                for (i in 0 until arr.length()) {
                    val o = arr.optJSONObject(i) ?: continue
                    val pObj = o.optJSONObject("problem") ?: continue
                    visit(
                        CfSubmission(
                            id = o.optLong("id", 0L),
                            contestId = o.optInt("contestId", 0),
                            creationTimeSeconds = o.optLong("creationTimeSeconds", 0L),
                            problem = parseProblemJson(pObj),
                            verdict = o.optString("verdict", ""),
                        ),
                    )
                }
                if (arr.length() < pageSize) {
                    return@withContext true
                }
                from += pageSize
            }
            false
        }

    private fun parseProblemJson(o: JSONObject): CfProblem {
        val tagsArr = o.optJSONArray("tags")
        val tags = if (tagsArr != null) {
            List(tagsArr.length()) { i -> tagsArr.optString(i, "") }.filter { it.isNotEmpty() }
        } else {
            emptyList()
        }
        return CfProblem(
            contestId = o.optInt("contestId", 0),
            index = o.optString("index", ""),
            name = o.optString("name", ""),
            type = o.optString("type", ""),
            rating = o.optInt("rating", 0),
            tags = tags,
        )
    }

    companion object {
        private val cfContestUrlRe =
            Regex("""(?i)codeforces\.com/(?:contest|gym)/(\d+)/problem/([A-Z0-9]+)""")
        private val cfProblemsetUrlRe =
            Regex("""(?i)codeforces\.com/problemset/problem/(\d+)/([A-Z0-9]+)""")
        private val cfShortRe =
            Regex("""(?i)^(\d+)\s*[#/\-\s]*([A-Z][0-9]*)$""")

        fun contestMatches(name: String, include: List<String>, exclude: List<String>): Boolean {
            for (ex in exclude) {
                if (ex.isNotEmpty() && name.contains(ex)) return false
            }
            for (inc in include) {
                if (inc.isNotEmpty() && name.contains(inc)) return true
            }
            return false
        }

        fun parseProblemInput(raw: String): Pair<Int, String>? {
            val s = raw.trim()
            if (s.isEmpty()) return null
            for (rx in listOf(cfContestUrlRe, cfProblemsetUrlRe, cfShortRe)) {
                val m = rx.find(s) ?: continue
                val cid = m.groupValues[1].toIntOrNull()
                val idx = m.groupValues[2].uppercase(Locale.US)
                if (cid != null && cid > 0 && idx.isNotEmpty()) {
                    return cid to idx
                }
            }
            return null
        }
    }
}
