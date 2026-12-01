package com.copperlit.app.sync

import android.app.job.JobInfo
import android.app.job.JobParameters
import android.app.job.JobScheduler
import android.app.job.JobService
import android.content.ComponentName
import android.content.Context
import com.copperlit.app.data.CopperlitDb
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import java.util.concurrent.TimeUnit

/**
 * Lightweight OS-scheduled background Drive sync (retries offline edits once network returns + periodic refresh).
 */
class BackgroundSyncJobService : JobService() {

    private val jobScope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
    private val jobs = mutableMapOf<Int, Job>()

    override fun onStartJob(params: JobParameters?): Boolean {
        params ?: return false
        val job = jobScope.launch(start = CoroutineStart.LAZY) {
            val reschedule = CopperlitDb(applicationContext).use { db ->
                val mgr = CloudSyncManager(applicationContext, db)
                mgr.getStatus().isConnected && runCatching { mgr.syncGoogleDrive(pollOnly = false) }.isFailure
            }
            if (jobs[params.jobId] === coroutineContext[Job]) {
                jobs.remove(params.jobId)
                jobFinished(params, reschedule)
            }
        }
        jobs.put(params.jobId, job)?.cancel()
        job.start()
        return true
    }

    override fun onStopJob(params: JobParameters?): Boolean {
        params?.let { jobs.remove(it.jobId)?.cancel() }
        return true
    }

    override fun onDestroy() {
        jobs.clear()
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
