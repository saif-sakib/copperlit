package com.copperlit.app.sync

import android.content.Context
import com.copperlit.app.R
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

data class LiveSyncBadgeState(
    val label: String = "Offline",
    val colorRes: Int = R.color.ink_secondary,
)

class InstantSyncCoordinator(
    context: Context,
    private val cloudSync: CloudSyncManager,
    private val onRemoteApplied: (timerUpdated: Boolean) -> Unit,
) {
    private val appContext = context.applicationContext
    private var scope: CoroutineScope? = null
    private var pollJob: Job? = null
    private var debounceJob: Job? = null
    private var syncsInProgress = 0

    private val _badge = MutableStateFlow(LiveSyncBadgeState())
    val badge = _badge.asStateFlow()

    fun startForegroundSync(coroutineScope: CoroutineScope) {
        scope = coroutineScope
        refreshConnection()
    }

    fun stopForegroundSync() {
        pollJob?.cancel()
        pollJob = null
        scope = null
    }

    fun refreshConnection() {
        refreshBadge()
        if (!cloudSync.getStatus().isConnected) {
            pollJob?.cancel()
            pollJob = null
            debounceJob?.cancel()
            return
        }
        BackgroundSyncJobService.schedulePeriodic(appContext)
        if (pollJob?.isActive == true) return
        pollJob = scope?.launch {
            var pollOnly = false
            while (isActive && cloudSync.getStatus().isConnected) {
                runCatching { syncDriveNow(pollOnly) }
                pollOnly = true
                delay(6000L)
            }
        }
    }

    fun notifyLocalChange(fast: Boolean = false) {
        val currentScope = scope ?: return
        if (!cloudSync.getStatus().isConnected) return
        debounceJob?.cancel()
        debounceJob = currentScope.launch {
            delay(if (fast) 500L else 1500L)
            if (!cloudSync.getStatus().isConnected) return@launch
            runCatching { syncDriveNow() }.onFailure {
                if (it !is CancellationException) BackgroundSyncJobService.schedulePendingSync(appContext)
            }
        }
    }

    suspend fun syncDriveNow(pollOnly: Boolean = false): CloudSyncOutcome {
        syncsInProgress++
        refreshBadge()
        return try {
            cloudSync.syncGoogleDrive(pollOnly).also { outcome ->
                if (outcome.changed) onRemoteApplied(outcome.timerUpdated)
            }
        } finally {
            syncsInProgress--
            refreshBadge()
        }
    }

    private fun refreshBadge() {
        _badge.value = when {
            syncsInProgress > 0 -> LiveSyncBadgeState("Syncing…", R.color.accent)
            cloudSync.getStatus().isConnected -> LiveSyncBadgeState("Drive · On", R.color.green)
            else -> LiveSyncBadgeState()
        }
    }
}
