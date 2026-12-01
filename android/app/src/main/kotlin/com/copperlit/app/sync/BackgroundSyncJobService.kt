package com.copperlit.app.sync

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import com.copperlit.app.data.CopperlitDb
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import java.util.concurrent.TimeUnit

/**
 * Lightweight OS-scheduled background Drive sync (retries offline edits once network returns + periodic refresh).
 */
class BackgroundSyncJobService : JobService() {

    private val jobScope = CoroutineScope(SupervisorJob() + Dispatchers.IO)

    override fun onStartJob(params: JobParameters?): Boolean {
        jobScope.launch {
            var reschedule = false
            val db = CopperlitDb(applicationContext)
            try {
                val mgr = CloudSyncManager(applicationContext, db)
                if (mgr.getStatus().isConnected) {
                    runCatching { mgr.syncGoogleDrive(pollOnly = false) }
                        .onFailure { reschedule = true }
                }
            } finally {
                db.close()
                jobFinished(params, reschedule)
            }
        }
        return true
    }

    override fun onStopJob(params: JobParameters?): Boolean = true

    override fun onDestroy() {
        jobScope.cancel()
        super.onDestroy()
    }

    companion object {
        private const val JOB_ID_PERIODIC = 4101
        private const val JOB_ID_PENDING = 4102

        fun schedulePeriodic(context: Context) {
            val js = context.getSystemService(Context.JOB_SCHEDULER_SERVICE) as? JobScheduler ?: return
            if (js.getPendingJob(JOB_ID_PERIODIC) != null) return
            val info = JobInfo.Builder(
                JOB_ID_PERIODIC,
                ComponentName(context, BackgroundSyncJobService::class.java),
            )
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setPeriodic(TimeUnit.MINUTES.toMillis(15))
                .build()
            js.schedule(info)
        }

        fun schedulePendingSync(context: Context) {
            val js = context.getSystemService(Context.JOB_SCHEDULER_SERVICE) as? JobScheduler ?: return
            val info = JobInfo.Builder(
                JOB_ID_PENDING,
                ComponentName(context, BackgroundSyncJobService::class.java),
            )
                .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY)
                .setMinimumLatency(1000L)
                .build()
            js.schedule(info)
        }
    }
}
