package com.copperlit.app.sync

import android.content.Context
import com.copperlit.app.R
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import java.util.concurrent.atomic.AtomicBoolean

data class LiveSyncBadgeState(
    val label: String = "Local",
    val colorRes: Int = R.color.ink_secondary,
    val syncing: Boolean = false,
    val lanOnline: Boolean = false,
    val driveConnected: Boolean = false,
)

/**
 * Coordinates sub-2s LAN/Tailscale sync + 6s conditional Google Drive sync and 500ms/1500ms local push debounce.
 */
class InstantSyncCoordinator(
    context: Context,
    private val cloudSync: CloudSyncManager,
    private val lanClient: LanClient,
    private val onRemoteApplied: (timerUpdated: Boolean) -> Unit,
) {
    private val appContext = context.applicationContext
    private var scope: CoroutineScope? = null
    private var pollJob: Job? = null
    private var debounceJob: Job? = null
    private val pushBusy = AtomicBoolean(false)

    private var lastLanDataVersion = ""
    private var lastLanTimerRev = -1L
    private var lastLanOnline = false
    private var lastDrivePollAtMs = 0L

    private val _badge = MutableStateFlow(LiveSyncBadgeState())
    val badge = _badge.asStateFlow()

    fun startForegroundSync(coroutineScope: CoroutineScope) {
        scope = coroutineScope
        refreshBadge(syncing = false)
        if (cloudSync.getStatus().isConnected) {
            BackgroundSyncJobService.schedulePeriodic(appContext)
        }
        if (pollJob?.isActive == true) return
        pollJob = coroutineScope.launch {
            var immediate = true
            while (isActive) {
                val lanReady = lanClient.isConfigured() && lanClient.getAutoSyncEnabled()
                if (lanReady) {
                    val probe = lanClient.probeLive()
                    val online = probe != null
                    val becameOnline = online && !lastLanOnline
                    val changedRemotely = probe != null && (
                        probe.dataVersion != lastLanDataVersion || probe.timerRev != lastLanTimerRev
                        )
                    lastLanOnline = online
                    if (probe != null && (becameOnline || changedRemotely)) {
                        runCatching { syncLanInternal(quiet = true) }
                            .onSuccess {
                                lastLanDataVersion = probe.dataVersion
                                lastLanTimerRev = probe.timerRev
                            }
                    } else {
                        refreshBadge(syncing = false)
                    }
                } else {
                    lastLanOnline = false
                }

                val now = System.currentTimeMillis()
                val driveConnected = cloudSync.getStatus().isConnected
                if (driveConnected && (immediate || now - lastDrivePollAtMs >= 6000L)) {
                    lastDrivePollAtMs = now
                    val pollOnly = !immediate
                    runCatching { syncDriveInternal(pollOnly = pollOnly) }
                }

                immediate = false
                delay(2500L)
            }
        }
    }

    fun stopForegroundSync() {
        pollJob?.cancel()
        pollJob = null
    }

    fun notifyLocalChange(fast: Boolean = false) {
        val sc = scope ?: return
        val hasLan = lanClient.isConfigured() && lanClient.getAutoSyncEnabled()
        val hasDrive = cloudSync.getStatus().isConnected
        if (!hasLan && !hasDrive) return

        debounceJob?.cancel()
        debounceJob = sc.launch {
            delay(if (fast) 500L else 1500L)
            if (hasLan) {
                runCatching { syncLanInternal(quiet = true) }
            }
            if (cloudSync.getStatus().isConnected) {
                val ok = runCatching { syncDriveInternal(pollOnly = false) }.isSuccess
                if (!ok) {
                    BackgroundSyncJobService.schedulePendingSync(appContext)
                }
            }
        }
    }

    suspend fun syncDriveNow(pollOnly: Boolean = false): CloudSyncOutcome = syncDriveInternal(pollOnly)

    suspend fun syncLanNow(): LanSyncOutcome = syncLanInternal(quiet = false)

    private suspend fun syncDriveInternal(pollOnly: Boolean): CloudSyncOutcome {
        refreshBadge(syncing = true)
        return try {
            val out = cloudSync.syncGoogleDrive(pollOnly = pollOnly)
            if (!out.notModified && (out.pulledProblems > 0 || out.pulledTopics > 0 || out.pulledSessions > 0 || out.timerUpdated || out.deletedItems > 0)) {
                onRemoteApplied(out.timerUpdated)
            }
            out
        } finally {
            refreshBadge(syncing = false)
        }
    }

    private suspend fun syncLanInternal(quiet: Boolean): LanSyncOutcome {
        if (!pushBusy.compareAndSet(false, true)) {
            return LanSyncOutcome(false, false, "Sync in progress")
        }
        refreshBadge(syncing = true)
        return try {
            val out = lanClient.syncWithPc()
            lastLanOnline = true
            if (out.changed || out.timerUpdated || !quiet) {
                onRemoteApplied(out.timerUpdated)
            }
            out
        } finally {
            pushBusy.set(false)
            refreshBadge(syncing = false)
        }
    }

    fun refreshBadge(syncing: Boolean = false) {
        val driveConn = cloudSync.getStatus().isConnected
        val (label, colRes) = when {
            syncing -> "Syncing..." to R.color.accent
            lastLanOnline && driveConn -> "Live · Drive" to R.color.green
            lastLanOnline -> "Live · PC" to R.color.green
            driveConn -> "Drive · On" to R.color.green
            lanClient.isConfigured() -> "PC Ready" to R.color.copper
            else -> "Offline" to R.color.ink_secondary
        }
        _badge.value = LiveSyncBadgeState(
            label = label,
            colorRes = colRes,
            syncing = syncing,
            lanOnline = lastLanOnline,
            driveConnected = driveConn,
        )
    }
}
