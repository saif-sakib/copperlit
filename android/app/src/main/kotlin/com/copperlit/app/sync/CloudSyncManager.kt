package com.copperlit.app.sync

import android.content.Context
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import java.util.concurrent.atomic.AtomicLong

data class CloudSyncOutcome(
    val notModified: Boolean = false,
    val changed: Boolean = false,
    val pulledProblems: Int = 0,
    val pulledTopics: Int = 0,
    val pulledSessions: Int = 0,
    val deletedItems: Int = 0,
    val timerUpdated: Boolean = false,
    val pushedChanges: Boolean = false,
    val summary: String = "Up to date",
)

class CloudSyncManager(
    context: Context,
    private val db: CopperlitDb,
) {
    private val auth = GoogleAuth(context)
    private val clockOffsetMs = AtomicLong(0L)
    private val drive = GoogleDriveClient { serverDateMs ->
        val raw = serverDateMs - System.currentTimeMillis()
        if (kotlin.math.abs(raw) >= 1500L) clockOffsetMs.set(raw) else clockOffsetMs.set(0L)
    }
    private companion object {
        val syncMutex = Mutex()
    }

    fun syncedNowMs(): Long = System.currentTimeMillis() + clockOffsetMs.get()

    fun getStatus(): StoredDriveAuth = auth.load()

    suspend fun beginPlayServicesConnect(activityContext: Context): PlayAuthOutcome =
        auth.requestPlayServicesAuthorization(activityContext)

    fun extractPlayServicesToken(activityContext: Context, data: android.content.Intent?): String =
        auth.extractTokenFromIntent(activityContext, data)

    suspend fun completePlayServicesConnect(accessToken: String): StoredDriveAuth {
        val current = auth.load()
        val email = runCatching { drive.fetchAccountEmail(accessToken) }.getOrDefault("")
        var file = drive.findSyncFile(accessToken)
        if (file == null) {
            val initialSnap = db.buildLocalSnapshot(syncedNowMs())
            file = drive.createSyncFile(accessToken, SyncJson.encodeSnapshot(initialSnap))
        }
        val saved = current.copy(
            authMode = GoogleAuth.AUTH_MODE_PLAY_SERVICES,
            accessToken = accessToken,
            refreshToken = "",
            expiryMs = System.currentTimeMillis() + 50 * 60_000L,
            email = email,
            driveFileId = file.id,
            lastChecksum = "",
            lastError = "",
        )
        auth.save(saved)
        syncGoogleDrive(pollOnly = false)
        return auth.load()
    }

    suspend fun connectGoogleDriveCustomOAuth(
        activityContext: Context,
        customClientId: String,
        customClientSecret: String,
    ): StoredDriveAuth {
        val current = auth.load()
        val (cid, csec) = GoogleAuth.resolveCredentials(
            customClientId,
            customClientSecret,
            current.clientId,
            current.clientSecret,
        )
        var tok = auth.authorizeLoopback(activityContext, cid, csec)
        val email = runCatching { drive.fetchAccountEmail(tok.accessToken) }.getOrDefault("")
        tok = tok.copy(email = email)

        var file = drive.findSyncFile(tok.accessToken)
        if (file == null) {
            val initialSnap = db.buildLocalSnapshot(syncedNowMs())
            file = drive.createSyncFile(tok.accessToken, SyncJson.encodeSnapshot(initialSnap))
        }
        val savedClientId = if (customClientId.trim().isNotEmpty() || current.clientId.isNotEmpty()) cid else ""
        val savedClientSecret = if (savedClientId.isNotEmpty()) csec else ""
        val saved = tok.copy(
            authMode = GoogleAuth.AUTH_MODE_CUSTOM_OAUTH,
            clientId = savedClientId,
            clientSecret = savedClientSecret,
            driveFileId = file.id,
            lastChecksum = "",
            lastError = "",
        )
        auth.save(saved)
        syncGoogleDrive(pollOnly = false)
        return auth.load()
    }

    suspend fun disconnectGoogleDrive() = syncMutex.withLock {
        auth.clearSessionKeepClient()
    }

    suspend fun syncGoogleDrive(pollOnly: Boolean = false): CloudSyncOutcome = withContext(Dispatchers.IO) {
        syncMutex.withLock { syncDrive(pollOnly) }
    }

    private suspend fun syncDrive(pollOnly: Boolean): CloudSyncOutcome {
        var cur = auth.load()
        if (!cur.isConnected) {
            throw IllegalStateException("Google Drive is not connected.")
        }

        return try {
            cur = ensureValidToken(cur, force = false)

            suspend fun <T> withRetry(block: suspend (String) -> T): T {
                return try {
                    block(cur.accessToken)
                } catch (e: GoogleApiException) {
                    val canRefresh = cur.authMode == GoogleAuth.AUTH_MODE_PLAY_SERVICES || cur.refreshToken.isNotEmpty()
                    if (e.statusCode == 401 && canRefresh) {
                        cur = ensureValidToken(cur, force = true)
                        block(cur.accessToken)
                    } else {
                        throw e
                    }
                }
            }

            var fileId = cur.driveFileId
            val knownChecksum = if (pollOnly) cur.lastChecksum else ""
            val fetchRes = withRetry { token ->
                try {
                    drive.fetchFileConditional(token, fileId, knownChecksum)
                } catch (e: GoogleApiException) {
                    if (e.statusCode == 404) {
                        val found = drive.findSyncFile(token)
                        if (found != null) {
                            fileId = found.id
                            cur = cur.copy(driveFileId = fileId, lastChecksum = "")
                            auth.save(cur)
                            drive.fetchFileConditional(token, fileId, "")
                        } else {
                            fileId = ""
                            DriveFetchResult(null, "", false)
                        }
                    } else {
                        throw e
                    }
                }
            }

            if (fetchRes.notModified) {
                return CloudSyncOutcome(notModified = true, summary = "Up to date")
            }

            val remoteEmpty = fetchRes.content.isNullOrBlank()
            val remote = if (remoteEmpty) {
                SyncSnapshot()
            } else {
                SyncMerge.normalizeSnapshot(SyncJson.decodeSnapshot(fetchRes.content!!))
            }

            val nowMs = syncedNowMs()
            val (merged, changes, changed) = db.mergeRemoteSnapshot(remote, nowMs)

            var pushed = false
            var finalChecksum = fetchRes.checksum
            if (fileId.isEmpty() || remoteEmpty || !SyncMerge.snapshotsEquivalent(remote, merged)) {
                val payload = SyncJson.encodeSnapshot(merged)
                withRetry { token ->
                    if (fileId.isEmpty()) {
                        val created = drive.createSyncFile(token, payload)
                        fileId = created.id
                        finalChecksum = created.md5Checksum
                    } else {
                        finalChecksum = drive.updateFile(token, fileId, payload)
                    }
                }
                pushed = true
            }

            val summary = formatSummary(changes, pushed)
            val syncAt = TimeFmt.formatUtc(nowMs)
            auth.save(
                cur.copy(
                    driveFileId = fileId,
                    lastChecksum = finalChecksum,
                    lastSyncAt = syncAt,
                    lastSyncSummary = summary,
                    lastError = "",
                ),
            )
            CloudSyncOutcome(
                notModified = false,
                changed = changed,
                pulledProblems = changes.pulledProblems,
                pulledTopics = changes.pulledTopics,
                pulledSessions = changes.pulledSessions,
                deletedItems = changes.deletedItems,
                timerUpdated = changes.adoptedTimer,
                pushedChanges = pushed,
                summary = summary,
            )
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            auth.save(cur.copy(lastError = e.message ?: "Google Drive sync failed"))
            throw e
        }
    }

    private suspend fun ensureValidToken(cur: StoredDriveAuth, force: Boolean): StoredDriveAuth {
        val expired = force || cur.accessToken.isEmpty() || System.currentTimeMillis() + 90_000L >= cur.expiryMs
        if (!expired) return cur
        if (cur.authMode == GoogleAuth.AUTH_MODE_PLAY_SERVICES) {
            val freshTok = auth.refreshPlayServicesToken(cur.accessToken)
            val email = cur.email.ifEmpty {
                runCatching { drive.fetchAccountEmail(freshTok) }.getOrDefault("")
            }
            val next = cur.copy(
                accessToken = freshTok,
                expiryMs = System.currentTimeMillis() + 50 * 60_000L,
                email = email,
            )
            auth.save(next)
            return next
        }
        val refreshed = auth.refreshToken(cur)
        val email = refreshed.email.ifEmpty {
            runCatching { drive.fetchAccountEmail(refreshed.accessToken) }.getOrDefault(cur.email)
        }
        val next = refreshed.copy(authMode = GoogleAuth.AUTH_MODE_CUSTOM_OAUTH, email = email)
        auth.save(next)
        return next
    }

    private fun formatSummary(st: MergeStats, pushed: Boolean): String {
        val parts = ArrayList<String>()
        if (st.pulledSessions > 0) parts.add("+${st.pulledSessions} sessions")
        if (st.pulledTopics > 0) parts.add("${st.pulledTopics} topics")
        if (st.pulledProblems > 0) parts.add("${st.pulledProblems} problems")
        if (st.deletedItems > 0) parts.add("-${st.deletedItems} deleted")
        if (st.adoptedTimer) parts.add("timer synced")
        if (pushed) parts.add("pushed to Drive")
        return if (parts.isEmpty()) "Up to date" else parts.joinToString(" · ")
    }
}
