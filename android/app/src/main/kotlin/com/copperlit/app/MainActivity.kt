package com.copperlit.app

import android.Manifest
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.content.pm.PackageManager
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.text.Editable
import android.text.TextUtils
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import android.widget.TextView
import androidx.activity.result.IntentSenderRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.lifecycle.lifecycleScope
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.copperlit.app.cf.CodeforcesSyncService
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import com.copperlit.app.sync.CloudSyncManager
import com.copperlit.app.sync.InstantSyncCoordinator
import com.copperlit.app.sync.PlayAuthOutcome
import com.copperlit.app.timer.GlassPillOverlay
import com.copperlit.app.timer.TimerService
import com.copperlit.app.ui.Dialogs
import com.copperlit.app.ui.FocusAmbientActivity
import com.copperlit.app.ui.ProblemAdapter
import com.copperlit.app.ui.SettingsTabView
import com.copperlit.app.ui.SevenDayChartView
import com.copperlit.app.ui.TimerRingView
import com.copperlit.app.ui.UiHelpers
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.nio.charset.StandardCharsets
import java.time.LocalDate
import java.util.UUID

private const val META_ASKED_COUNTDOWN_NOTIFICATIONS = "asked_countdown_notifications"

class MainActivity : AppCompatActivity(), SettingsTabView.Callbacks {

    private enum class Tab { TIMER, TODAY, QUEUE, SETTINGS }
    private enum class QueueFilter { PENDING, DUE, SOLVED, ALL }

    private lateinit var db: CopperlitDb
    private lateinit var cfSync: CodeforcesSyncService
    private lateinit var cloudSync: CloudSyncManager
    private lateinit var syncCoordinator: InstantSyncCoordinator

    private var timerService: TimerService? = null
    private var serviceBound = false
    private var serviceObserverJob: Job? = null
    private var eventsObserverJob: Job? = null
    private var badgeObserverJob: Job? = null
    private var latestTimer = TimerSnapshot()
    private var lastRenderedTargetKey = ""

    private var activeTab = Tab.TIMER
    private var queueFilter = QueueFilter.PENDING
    private var queueSort = SORT_PRIORITY
    private var queueQuery = ""
    private var cfSyncBusy = false
    private var launchCfChecked = false
    private var lastTimerVisualKey = ""
    private var lastToggleVisualKey = ""
    private var lastLiveBannerVisualKey = ""

    private var pendingOverlayEnable = false
    private var pendingDeleteSessionId: String? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    private val clearDeleteConfirm = Runnable {
        pendingDeleteSessionId = null
        refreshTodayViews()
    }

    private class NavItemView(
        val root: LinearLayout,
        val pillFrame: FrameLayout,
        val pillBg: View,
        val icon: ImageView,
        val label: TextView,
        val badgeView: TextView? = null,
        val dotView: View? = null,
    )

    // Header, Live Banner & Bottom Nav
    private lateinit var headerSyncPill: LinearLayout
    private lateinit var headerSyncDot: View
    private lateinit var headerSyncBadge: TextView
    private lateinit var liveTimerBanner: LinearLayout
    private lateinit var liveBannerDot: View
    private lateinit var liveBannerTitle: TextView
    private lateinit var liveBannerClock: TextView
    private lateinit var liveBannerBtn: TextView
    private lateinit var contentHost: FrameLayout
    private lateinit var bottomDivider: View
    private lateinit var bottomNav: LinearLayout
    private val tabContainers = HashMap<Tab, View>()
    private val navItems = HashMap<Tab, NavItemView>()
    private var navTimerLiveDot: View? = null
    private var navQueueDueBadge: TextView? = null

    // Timer Tab
    private lateinit var targetAccentBar: View
    private lateinit var timerKindBadge: TextView
    private lateinit var timerTargetTitle: TextView
    private lateinit var timerTargetMeta: TextView
    private lateinit var timerBankedPill: TextView
    private lateinit var timerOpenCfBtn: TextView
    private lateinit var modeUpBtn: TextView
    private lateinit var modeDownBtn: TextView
    private lateinit var countdownPresetRow: HorizontalScrollView
    private val presetBtns = HashMap<Int, TextView>()
    private lateinit var customPresetBtn: TextView
    private lateinit var timerRing: TimerRingView
    private lateinit var timerClockText: TextView
    private lateinit var timerStateHint: TextView
    private lateinit var timerRingSubHint: TextView
    private lateinit var timerToggleBtn: TextView
    private lateinit var timerResetBtn: TextView
    private lateinit var takeBreakBtn: TextView
    private lateinit var breakTotalsText: TextView
    private lateinit var timerSaveBtn: TextView
    private lateinit var timerSaveSolvedBtn: TextView
    private lateinit var timerPillBtn: TextView
    private lateinit var topicsListContainer: LinearLayout

    // Today Tab
    private lateinit var todayStudiedVal: TextView
    private lateinit var todayGoalSub: TextView
    private lateinit var todayGoalFill: View
    private lateinit var todayGoalTrack: LinearLayout
    private lateinit var todaySolvedVal: TextView
    private lateinit var todaySolvedSub: TextView
    private lateinit var todaySolvedFill: View
    private lateinit var todaySolvedTrack: LinearLayout
    private lateinit var todayStudyStreakVal: TextView
    private lateinit var todayStudyStreakSub: TextView
    private lateinit var todaySolveStreakVal: TextView
    private lateinit var todaySolveStreakSub: TextView
    private lateinit var breakdownContainer: LinearLayout
    private lateinit var sevenDayChart: SevenDayChartView
    private lateinit var sevenDayDetailText: TextView
    private lateinit var sessionsContainer: LinearLayout

    // Queue Tab
    private lateinit var queueQuickSetupCard: LinearLayout
    private lateinit var queueQuickHandleInput: EditText
    private lateinit var queueSyncCfBtn: TextView
    private lateinit var queueSearchBox: LinearLayout
    private lateinit var queueSearchClearBtn: ImageView
    private lateinit var queueCountBadge: TextView
    private lateinit var queueSortBtn: TextView
    private val queueFilterBtns = HashMap<QueueFilter, TextView>()
    private lateinit var queueRecycler: RecyclerView
    private lateinit var queueEmptyContainer: LinearLayout
    private lateinit var problemAdapter: ProblemAdapter

    // Dedicated Sync & Settings Tabs
    private lateinit var settingsTabView: SettingsTabView

    private val notifPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ -> }

    private val googleConsentLauncher = registerForActivityResult(
        ActivityResultContracts.StartIntentSenderForResult(),
    ) { result ->
        if (result.resultCode != RESULT_OK) {
            settingsTabView.setDriveStatusLine("Google sign-in cancelled")
            UiHelpers.toast(this, "Google sign-in cancelled")
            return@registerForActivityResult
        }
        lifecycleScope.launch {
            val outcome = runCatching {
                val tok = withContext(Dispatchers.IO) {
                    cloudSync.extractPlayServicesToken(this@MainActivity, result.data)
                }
                cloudSync.completePlayServicesConnect(tok)
            }
            if (outcome.isSuccess) {
                timerService?.reloadFromDb()
                syncCoordinator.refreshConnection()
                refreshAllDataViews()
                UiHelpers.toast(this@MainActivity, "Google Drive connected")
            } else {
                val msg = outcome.exceptionOrNull()?.message ?: "Google Drive authorization failed"
                settingsTabView.setDriveStatusLine(msg)
                UiHelpers.toast(this@MainActivity, msg)
            }
        }
    }

    private val exportJsonLauncher = registerForActivityResult(
        ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val res = runCatching {
                val json = withContext(Dispatchers.IO) {
                    SyncJson.encodeSnapshot(db.buildLocalSnapshot(cloudSync.syncedNowMs()))
                }
                withContext(Dispatchers.IO) {
                    contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(json.toByteArray(StandardCharsets.UTF_8))
                    } ?: error("Unable to open output file")
                }
            }
            UiHelpers.toast(
                this@MainActivity,
                if (res.isSuccess) "Exported Copperlit backup JSON"
                else "Export failed: ${res.exceptionOrNull()?.message}",
            )
        }
    }

    private val importJsonLauncher = registerForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val res = runCatching {
                val raw = withContext(Dispatchers.IO) {
                    contentResolver.openInputStream(uri)?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() }
                        ?: error("Unable to read selected file")
                }
                withContext(Dispatchers.IO) {
                    val remote = SyncJson.decodeSnapshot(raw)
                    db.mergeRemoteSnapshot(remote, cloudSync.syncedNowMs()).stats
                }
            }
            if (res.isSuccess) {
                val stats = res.getOrThrow()
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(
                    this@MainActivity,
                    "Imported +${stats.pulledProblems} problems, +${stats.pulledSessions} sessions",
                )
            } else {
                UiHelpers.toast(this@MainActivity, "Import failed: ${res.exceptionOrNull()?.message}")
            }
        }
    }

    private val exportCsvLauncher = registerForActivityResult(
        ActivityResultContracts.CreateDocument("text/csv"),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val res = runCatching {
                val csv = withContext(Dispatchers.IO) { db.exportProblemsCsv() }
                withContext(Dispatchers.IO) {
                    contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(csv.toByteArray(StandardCharsets.UTF_8))
                    } ?: error("Unable to open CSV file")
                }
            }
            UiHelpers.toast(
                this@MainActivity,
                if (res.isSuccess) "Exported problems CSV"
                else "CSV export failed: ${res.exceptionOrNull()?.message}",
            )
        }
    }

    private val importCsvLauncher = registerForActivityResult(
        ActivityResultContracts.OpenDocument(),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val res = runCatching {
                val raw = withContext(Dispatchers.IO) {
                    contentResolver.openInputStream(uri)?.bufferedReader(StandardCharsets.UTF_8)?.use { it.readText() }
                        ?: error("Unable to read CSV file")
                }
                withContext(Dispatchers.IO) { db.importProblemsCsv(raw) }
            }
            if (res.isSuccess) {
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this@MainActivity, "Imported ${res.getOrThrow()} CSV rows")
            } else {
                UiHelpers.toast(this@MainActivity, "CSV import failed: ${res.exceptionOrNull()?.message}")
            }
        }
    }

    private val serviceConn = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as? TimerService.LocalBinder)?.getService() ?: return
            timerService = svc
            svc.refreshOverlaySettings()
            serviceObserverJob?.cancel()
            eventsObserverJob?.cancel()

            serviceObserverJob = lifecycleScope.launch {
                svc.snapshot.collectLatest { snap ->
                    latestTimer = snap
                    renderTimerSnapshot(snap)
                }
            }
            eventsObserverJob = lifecycleScope.launch {
                svc.events.collect { ev ->
                    when {
                        ev == "changed" -> syncCoordinator.notifyLocalChange(fast = true)
                        ev.startsWith("saved:") -> {
                            refreshTodayViews()
                            refreshTimerTopics()
                            refreshQueueList()
                            syncCoordinator.notifyLocalChange(fast = false)
                        }
                    }
                }
            }
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            timerService = null
            serviceObserverJob?.cancel()
            eventsObserverJob?.cancel()
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        savedInstanceState?.let {
            activeTab = Tab.entries.getOrElse(it.getInt("tab")) { Tab.TIMER }
            pendingOverlayEnable = it.getBoolean("pendingOverlayEnable")
        }
        WindowCompat.setDecorFitsSystemWindows(window, false)
        WindowInsetsControllerCompat(window, window.decorView).apply {
            isAppearanceLightStatusBars = false
            isAppearanceLightNavigationBars = false
        }

        db = CopperlitDb(applicationContext)
        cfSync = CodeforcesSyncService(db)
        cloudSync = CloudSyncManager(applicationContext, db)
        syncCoordinator = InstantSyncCoordinator(
            context = applicationContext,
            cloudSync = cloudSync,
            onRemoteApplied = { timerUpdated ->
                if (timerUpdated) {
                    timerService?.reloadFromDb()
                }
                refreshAllDataViews()
            },
        )

        setContentView(buildRootView())
        badgeObserverJob = lifecycleScope.launch {
            syncCoordinator.badge.collectLatest { st ->
                refreshSyncBadge(st.label, st.colorRes)
                if (activeTab == Tab.SETTINGS) refreshSyncViews()
            }
        }

        selectTab(activeTab)
        refreshAllDataViews()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putInt("tab", activeTab.ordinal)
        outState.putBoolean("pendingOverlayEnable", pendingOverlayEnable)
    }

    override fun onStart() {
        super.onStart()
        if (pendingOverlayEnable) {
            pendingOverlayEnable = false
            if (GlassPillOverlay.canDrawOverlays(this)) db.setMeta(GlassPillOverlay.META_ENABLED, "1")
        }
        val intent = Intent(this, TimerService::class.java)
        serviceBound = bindService(intent, serviceConn, Context.BIND_AUTO_CREATE)
        refreshAllDataViews()
        syncCoordinator.startForegroundSync(lifecycleScope)
        maybeAutoSyncCodeforcesOnLaunch()
    }

    override fun onStop() {
        super.onStop()
        syncCoordinator.stopForegroundSync()
        serviceObserverJob?.cancel()
        eventsObserverJob?.cancel()
        if (serviceBound) {
            timerService?.keepPausedPillInBackground()
            unbindService(serviceConn)
            serviceBound = false
        }
        timerService = null
    }

    override fun onDestroy() {
        mainHandler.removeCallbacks(clearDeleteConfirm)
        badgeObserverJob?.cancel()
        db.close()
        super.onDestroy()
    }

    private fun buildRootView(): View {
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.bg))
            layoutParams = ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }

        val headerH = UiHelpers.dp(this, 14)
        val headerV = UiHelpers.dp(this, 10)
        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.surface))
            setPadding(headerH, headerV, headerH, headerV)
        }
        val brandBadge = FrameLayout(this).apply {
            val sz = UiHelpers.dp(this@MainActivity, 28)
            layoutParams = LinearLayout.LayoutParams(sz, sz)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 8).toFloat()
                setColor(0xFF163F43.toInt())
            }
            val icon = ImageView(this@MainActivity).apply {
                val iconSz = UiHelpers.dp(this@MainActivity, 20)
                layoutParams = FrameLayout.LayoutParams(iconSz, iconSz, Gravity.CENTER)
                setImageResource(R.drawable.ic_brand_hourglass)
                contentDescription = "Copperlit"
            }
            addView(icon)
        }
        val brandTitle = UiHelpers.makeLabel(this, "Copperlit", sizeSp = 17.5f, bold = true).apply {
            letterSpacing = -0.02f
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 9)
            }
        }
        headerSyncDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.ink_secondary), sizeDp = 7)
        headerSyncBadge = UiHelpers.makeLabel(this, "Offline", sizeSp = 11.5f, colorRes = R.color.ink_secondary, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(this@MainActivity, 6) }
        }
        headerSyncPill = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            isClickable = true
            isFocusable = true
            setPadding(UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 5), UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 5))
            background = UiHelpers.makeRippleBg(
                fillColor = Color.argb(38, 125, 139, 158),
                cornerRadiusPx = UiHelpers.dp(this@MainActivity, 999).toFloat(),
            )
            addView(headerSyncDot)
            addView(headerSyncBadge)
            setOnClickListener {
                UiHelpers.hapticTick(this)
                selectTab(Tab.SETTINGS)
                settingsTabView.scrollTo(0, 0)
            }
        }
        header.addView(brandBadge)
        header.addView(brandTitle)
        header.addView(headerSyncPill)

        val topDivider = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 1))
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.border))
        }

        // Live running timer banner shown when browsing Today/Queue/Settings
        liveTimerBanner = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            visibility = View.GONE
            isClickable = true
            isFocusable = true
            setPadding(UiHelpers.dp(this@MainActivity, 12), UiHelpers.dp(this@MainActivity, 8), UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 8))
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                leftMargin = UiHelpers.dp(this@MainActivity, 14)
                rightMargin = UiHelpers.dp(this@MainActivity, 14)
                topMargin = UiHelpers.dp(this@MainActivity, 8)
            }
            background = UiHelpers.makeRippleBg(
                fillColor = Color.argb(34, 34, 197, 94),
                cornerRadiusPx = UiHelpers.dp(this@MainActivity, 12).toFloat(),
                strokeColor = Color.argb(120, 34, 197, 94),
                strokeWidthPx = UiHelpers.dp(this@MainActivity, 1),
            )
            setOnClickListener {
                UiHelpers.hapticTick(this)
                selectTab(Tab.TIMER)
            }
        }
        liveBannerDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.green), sizeDp = 8)
        liveBannerTitle = UiHelpers.makeLabel(this, "", sizeSp = 13f, bold = true).apply {
            isSingleLine = true
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 8)
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        liveBannerClock = UiHelpers.makeLabel(this, "00:00", sizeSp = 13.5f, bold = true, tabular = true).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 8) }
        }
        liveBannerBtn = UiHelpers.makeButton(this, "Pause", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.hapticTick(liveBannerBtn)
            handleToggleTimer()
        }.apply {
            minimumHeight = UiHelpers.dp(this@MainActivity, 30)
            setPadding(UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 4), UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 4))
            textSize = 11.5f
        }
        liveTimerBanner.addView(liveBannerDot)
        liveTimerBanner.addView(liveBannerTitle)
        liveTimerBanner.addView(liveBannerClock)
        liveTimerBanner.addView(liveBannerBtn)

        contentHost = FrameLayout(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        settingsTabView = SettingsTabView(this, this)
        tabContainers[Tab.TIMER] = buildTimerTab()
        tabContainers[Tab.TODAY] = buildTodayTab()
        tabContainers[Tab.QUEUE] = buildQueueTab()
        tabContainers[Tab.SETTINGS] = settingsTabView
        tabContainers.values.forEach {
            it.visibility = View.GONE
            contentHost.addView(it)
        }

        bottomDivider = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 1))
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.border))
        }

        val navH = UiHelpers.dp(this, 6)
        val navV = UiHelpers.dp(this, 6)
        bottomNav = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.surface))
            setPadding(navH, navV, navH, navV)
        }
        data class NavSpec(val tab: Tab, val label: String, val iconRes: Int)
        listOf(
            NavSpec(Tab.TIMER, "Timer", R.drawable.ic_nav_timer),
            NavSpec(Tab.TODAY, "Today", R.drawable.ic_nav_today),
            NavSpec(Tab.QUEUE, "Queue", R.drawable.ic_nav_queue),
            NavSpec(Tab.SETTINGS, "Settings", R.drawable.ic_nav_settings),
        ).forEach { spec ->
            val pillBg = View(this).apply {
                layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
                background = GradientDrawable().apply {
                    cornerRadius = UiHelpers.dp(this@MainActivity, 14).toFloat()
                    setColor(Color.TRANSPARENT)
                }
            }
            val iconView = ImageView(this).apply {
                val sz = UiHelpers.dp(this@MainActivity, 20)
                layoutParams = FrameLayout.LayoutParams(sz, sz, Gravity.CENTER)
                setImageResource(spec.iconRes)
                setColorFilter(UiHelpers.c(this@MainActivity, R.color.ink_muted))
            }
            val pillFrame = FrameLayout(this).apply {
                layoutParams = LinearLayout.LayoutParams(UiHelpers.dp(this@MainActivity, 54), UiHelpers.dp(this@MainActivity, 28))
                addView(pillBg)
                addView(iconView)
            }
            var dotView: View? = null
            var badgeView: TextView? = null
            if (spec.tab == Tab.TIMER) {
                dotView = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.green), sizeDp = 7).apply {
                    visibility = View.GONE
                    layoutParams = FrameLayout.LayoutParams(UiHelpers.dp(this@MainActivity, 7), UiHelpers.dp(this@MainActivity, 7), Gravity.TOP or Gravity.END).apply {
                        topMargin = UiHelpers.dp(this@MainActivity, 2)
                        marginEnd = UiHelpers.dp(this@MainActivity, 8)
                    }
                }
                navTimerLiveDot = dotView
                pillFrame.addView(dotView)
            } else if (spec.tab == Tab.QUEUE) {
                badgeView = TextView(this).apply {
                    visibility = View.GONE
                    textSize = 9.5f
                    setTypeface(typeface, Typeface.BOLD)
                    setTextColor(UiHelpers.c(this@MainActivity, R.color.bg))
                    gravity = Gravity.CENTER
                    includeFontPadding = false
                    minWidth = UiHelpers.dp(this@MainActivity, 16)
                    setPadding(UiHelpers.dp(this@MainActivity, 4), UiHelpers.dp(this@MainActivity, 1), UiHelpers.dp(this@MainActivity, 4), UiHelpers.dp(this@MainActivity, 1))
                    background = GradientDrawable().apply {
                        cornerRadius = UiHelpers.dp(this@MainActivity, 999).toFloat()
                        setColor(UiHelpers.c(this@MainActivity, R.color.copper))
                    }
                    layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, UiHelpers.dp(this@MainActivity, 15), Gravity.TOP or Gravity.END).apply {
                        marginEnd = UiHelpers.dp(this@MainActivity, 3)
                    }
                }
                navQueueDueBadge = badgeView
                pillFrame.addView(badgeView)
            }
            val labelView = UiHelpers.makeLabel(this, spec.label, sizeSp = 11f, colorRes = R.color.ink_muted).apply {
                gravity = Gravity.CENTER
                layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                    topMargin = UiHelpers.dp(this@MainActivity, 3)
                }
            }
            val itemRoot = LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                minimumHeight = UiHelpers.dp(this@MainActivity, 54)
                isClickable = true
                isFocusable = true
                setPadding(0, UiHelpers.dp(this@MainActivity, 4), 0, UiHelpers.dp(this@MainActivity, 4))
                background = UiHelpers.makeRippleBg(Color.TRANSPARENT, UiHelpers.dp(this@MainActivity, 12).toFloat())
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(this@MainActivity, 2)
                    marginEnd = UiHelpers.dp(this@MainActivity, 2)
                }
                addView(pillFrame)
                addView(labelView)
                setOnClickListener {
                    UiHelpers.hapticTick(this)
                    selectTab(spec.tab)
                }
            }
            navItems[spec.tab] = NavItemView(itemRoot, pillFrame, pillBg, iconView, labelView, badgeView, dotView)
            bottomNav.addView(itemRoot)
        }

        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            val imeVisible = insets.isVisible(WindowInsetsCompat.Type.ime())
            header.setPadding(headerH + bars.left, headerV + bars.top, headerH + bars.right, headerV)
            contentHost.setPadding(bars.left, 0, bars.right, if (imeVisible) ime.bottom else 0)
            bottomDivider.visibility = if (imeVisible) View.GONE else View.VISIBLE
            bottomNav.visibility = if (imeVisible) View.GONE else View.VISIBLE
            bottomNav.setPadding(navH + bars.left, navV, navH + bars.right, navV + bars.bottom)
            insets
        }

        root.addView(header)
        root.addView(topDivider)
        root.addView(liveTimerBanner)
        root.addView(contentHost)
        root.addView(bottomDivider)
        root.addView(bottomNav)
        return root
    }

    private fun selectTab(tab: Tab) {
        val changed = activeTab != tab
        activeTab = tab
        tabContainers.forEach { (t, v) ->
            v.animate().cancel()
            if (t == tab) {
                if (changed && v.visibility != View.VISIBLE) {
                    v.alpha = 0f
                    v.visibility = View.VISIBLE
                    v.animate().alpha(1f).setDuration(130L).start()
                } else {
                    v.alpha = 1f
                    v.visibility = View.VISIBLE
                }
            } else {
                v.visibility = View.GONE
                v.alpha = 1f
            }
        }
        navItems.forEach { (t, item) ->
            val selected = t == tab
            val tintCol = UiHelpers.c(this, if (selected) R.color.accent else R.color.ink_muted)
            item.icon.setColorFilter(tintCol)
            item.label.setTextColor(tintCol)
            item.label.setTypeface(null, if (selected) Typeface.BOLD else Typeface.NORMAL)
            UiHelpers.unwrapGradient(item.pillBg.background)?.setColor(
                if (selected) Color.argb(42, 56, 189, 248) else Color.TRANSPARENT,
            )
        }
        renderLiveTimerBanner(latestTimer)
        when (tab) {
            Tab.TODAY -> refreshTodayViews()
            Tab.QUEUE -> refreshQueueList()
            Tab.SETTINGS -> {
                refreshSyncViews()
                refreshSettingsViews()
            }
            Tab.TIMER -> refreshTimerTopics()
        }
    }

    // -------------------------------------------------------------------------
    // Timer Tab
    // -------------------------------------------------------------------------

    private fun buildTimerTab(): View {
        val scroll = ScrollView(this)
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, UiHelpers.dp(this@MainActivity, 24))
        }

        val targetCard = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
            setBackgroundResource(R.drawable.bg_card)
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, p)
        }
        targetAccentBar = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                UiHelpers.dp(this@MainActivity, 4),
                ViewGroup.LayoutParams.MATCH_PARENT,
            ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 12) }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                setColor(UiHelpers.c(this@MainActivity, R.color.accent))
            }
        }
        val targetBody = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val targetTop = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        timerKindBadge = UiHelpers.makePill(
            this,
            "TOPIC",
            Color.argb(40, 56, 189, 248),
            UiHelpers.c(this, R.color.accent),
        )
        timerBankedPill = UiHelpers.makePill(
            this,
            "Total 0m",
            UiHelpers.c(this, R.color.surface2),
            UiHelpers.c(this, R.color.ink_secondary),
        ).apply { fontFeatureSettings = "tnum" }
        timerOpenCfBtn = UiHelpers.makeButton(
            this,
            "Open CF",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_open_external,
            iconSizeDp = 13,
        ) {
            val prob = db.getProblem(latestTimer.key) ?: return@makeButton
            UiHelpers.openExternalUrl(this, prob.problemUrl.ifEmpty { cfProblemUrl(prob.contestId, prob.index) })
        }.apply {
            visibility = View.GONE
            minimumHeight = UiHelpers.dp(this@MainActivity, 28)
            setPadding(UiHelpers.dp(this@MainActivity, 9), UiHelpers.dp(this@MainActivity, 4), UiHelpers.dp(this@MainActivity, 9), UiHelpers.dp(this@MainActivity, 4))
            textSize = 11.5f
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = UiHelpers.dp(this@MainActivity, 6) }
        }
        val spacer = View(this).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        targetTop.addView(timerKindBadge)
        targetTop.addView(spacer)
        targetTop.addView(timerBankedPill)
        targetTop.addView(timerOpenCfBtn)

        timerTargetTitle = UiHelpers.makeLabel(this, "Select topic or problem", sizeSp = 17f, bold = true).apply {
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
        }
        timerTargetMeta = UiHelpers.makeLabel(this, "", sizeSp = 12.5f, colorRes = R.color.ink_secondary)
        targetBody.addView(targetTop)
        targetBody.addView(UiHelpers.space(this, heightDp = 8))
        targetBody.addView(timerTargetTitle)
        targetBody.addView(UiHelpers.space(this, heightDp = 3))
        targetBody.addView(timerTargetMeta)
        targetCard.addView(targetAccentBar)
        targetCard.addView(targetBody)

        val timerCard = UiHelpers.makeCard(this, padDp = 16)
        val modeRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            setBackgroundResource(R.drawable.bg_surface2)
            val pad = UiHelpers.dp(this@MainActivity, 4)
            setPadding(pad, pad, pad, pad)
        }
        modeUpBtn = UiHelpers.makeButton(this, "Stopwatch", R.drawable.bg_pill, compact = true) {
            UiHelpers.hapticTick(modeUpBtn)
            timerService?.setMode("up")
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        modeDownBtn = UiHelpers.makeButton(this, "Countdown", R.drawable.bg_pill, compact = true) {
            UiHelpers.hapticTick(modeDownBtn)
            timerService?.setMode("down")
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        modeRow.addView(modeUpBtn)
        modeRow.addView(modeDownBtn)

        val presets = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
        }
        countdownPresetRow = HorizontalScrollView(this).apply {
            isFillViewport = true
            isHorizontalScrollBarEnabled = false
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
            addView(presets, FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT))
        }
        listOf(15, 25, 30, 45, 60).forEach { m ->
            val btn = UiHelpers.makeButton(this, "${m}m", R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(presets)
                timerService?.setLimitMinutes(m)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    1f,
                ).apply {
                    marginEnd = UiHelpers.dp(this@MainActivity, 5)
                }
            }
            presetBtns[m] = btn
            presets.addView(btn)
        }
        customPresetBtn = UiHelpers.makeButton(this, "Custom", R.drawable.bg_btn_secondary, compact = true) {
            Dialogs.showCustomMinutesDialog(this, latestTimer.limitMin) { mins ->
                timerService?.setLimitMinutes(mins)
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        presets.addView(customPresetBtn)

        val ringSize = UiHelpers.dp(this, 208)
        val ringFrame = FrameLayout(this).apply {
            isClickable = true
            isFocusable = true
            contentDescription = "Focus timer ring, tap to start or pause"
            layoutParams = LinearLayout.LayoutParams(ringSize, ringSize).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                topMargin = UiHelpers.dp(this@MainActivity, 14)
                bottomMargin = UiHelpers.dp(this@MainActivity, 14)
            }
            setOnClickListener {
                UiHelpers.hapticTick(this)
                handleToggleTimer()
            }
        }
        timerRing = TimerRingView(this).apply {
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        val ringCenter = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            layoutParams = FrameLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.MATCH_PARENT)
        }
        timerStateHint = UiHelpers.makeLabel(this, "READY", sizeSp = 11f, colorRes = R.color.ink_muted, bold = true).apply {
            gravity = Gravity.CENTER
            letterSpacing = 0.1f
        }
        timerClockText = UiHelpers.makeLabel(this, "00:00", sizeSp = 38f, bold = true, tabular = true).apply {
            gravity = Gravity.CENTER
        }
        timerRingSubHint = UiHelpers.makeLabel(this, "30s min to save", sizeSp = 11f, colorRes = R.color.ink_muted).apply {
            gravity = Gravity.CENTER
            isSingleLine = true
        }
        ringCenter.addView(timerStateHint)
        ringCenter.addView(UiHelpers.space(this, heightDp = 2))
        ringCenter.addView(timerClockText)
        ringCenter.addView(UiHelpers.space(this, heightDp = 2))
        ringCenter.addView(timerRingSubHint)
        ringFrame.addView(timerRing)
        ringFrame.addView(ringCenter)

        timerToggleBtn = UiHelpers.makeButton(
            this,
            "Start Focus",
            R.drawable.bg_btn_primary,
            iconRes = R.drawable.ic_play,
        ) {
            UiHelpers.hapticTick(timerToggleBtn)
            handleToggleTimer()
        }.apply {
            minimumHeight = UiHelpers.dp(this@MainActivity, 48)
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }

        val secondaryControls = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 8) }
        }
        takeBreakBtn = UiHelpers.makeButton(
            this,
            "Take Break",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_break,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(takeBreakBtn)
            timerService?.startBreak()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        timerResetBtn = UiHelpers.makeButton(
            this,
            "Reset",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_reset,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(timerResetBtn)
            timerService?.reset()
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        secondaryControls.addView(takeBreakBtn)
        secondaryControls.addView(timerResetBtn)

        breakTotalsText = UiHelpers.makeLabel(this, "", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            gravity = Gravity.CENTER
            visibility = View.GONE
            setPadding(0, UiHelpers.dp(this@MainActivity, 8), 0, 0)
        }

        val saveControls = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        timerSaveBtn = UiHelpers.makeButton(
            this,
            "Save Session",
            R.drawable.bg_btn_success,
            iconRes = R.drawable.ic_check,
            iconSizeDp = 16,
        ) {
            saveTimerSession(markSolved = false)
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        timerSaveSolvedBtn = UiHelpers.makeButton(
            this,
            "Save & Solved",
            R.drawable.bg_btn_primary,
            iconRes = R.drawable.ic_check,
            iconSizeDp = 16,
        ) {
            saveTimerSession(markSolved = true)
        }.apply {
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        saveControls.addView(timerSaveBtn)
        saveControls.addView(timerSaveSolvedBtn)

        timerCard.addView(modeRow)
        timerCard.addView(countdownPresetRow)
        timerCard.addView(ringFrame)
        timerCard.addView(timerToggleBtn)
        timerCard.addView(secondaryControls)
        timerCard.addView(breakTotalsText)
        timerCard.addView(saveControls)

        // Compact floating Glass Pill + AOD Lock-Screen quick strip below Timer Hero Card
        val overlayBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            )
        }
        timerPillBtn = UiHelpers.makeButton(
            this,
            "Glass Pill: Off",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_pill,
            iconSizeDp = 15,
        ) {
            UiHelpers.hapticTick(timerPillBtn)
            val active = db.getMeta(GlassPillOverlay.META_ENABLED) == "1" && GlassPillOverlay.canDrawOverlays(this)
            onTogglePill(!active)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        val aodQuickBtn = UiHelpers.makeButton(
            this,
            "AOD Mode",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_aod,
            iconSizeDp = 15,
        ) {
            onOpenAmbientMode()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        overlayBar.addView(timerPillBtn)
        overlayBar.addView(aodQuickBtn)

        val topicsCard = UiHelpers.makeCard(this, padDp = 14)
        val topicsHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val topicsTitle = UiHelpers.makeLabel(this, "Study Topics", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val addTopicBtn = UiHelpers.makeButton(
            this,
            "New Topic",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            Dialogs.showNewTopicDialog(this) { name, cat, colHex ->
                val created = db.createTopic(name, cat, colHex)
                selectTimerTarget(KIND_TOPIC, created.id)
                refreshTimerTopics()
                syncCoordinator.notifyLocalChange(fast = false)
            }
        }
        topicsHdr.addView(topicsTitle)
        topicsHdr.addView(addTopicBtn)
        topicsListContainer = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        topicsCard.addView(topicsHdr)
        topicsCard.addView(UiHelpers.space(this, heightDp = 10))
        topicsCard.addView(topicsListContainer)

        col.addView(targetCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(timerCard)
        col.addView(UiHelpers.space(this, heightDp = 10))
        col.addView(overlayBar)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(topicsCard)
        scroll.addView(col)
        return scroll
    }

    private fun handleToggleTimer() {
        val svc = timerService ?: return
        val snap = svc.snapshot.value
        if (snap.onBreak) {
            svc.toggle()
            return
        }
        if (snap.key.isBlank()) {
            UiHelpers.toast(this, "Select a study topic or problem first.")
            return
        }
        svc.toggle()
        if (!snap.running && snap.mode == "down") requestCountdownNotifications()
    }

    private fun requestCountdownNotifications() {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        val permission = Manifest.permission.POST_NOTIFICATIONS
        if (ContextCompat.checkSelfPermission(this, permission) == PackageManager.PERMISSION_GRANTED) return
        if (db.getMeta(META_ASKED_COUNTDOWN_NOTIFICATIONS) == "1") return
        db.setMeta(META_ASKED_COUNTDOWN_NOTIFICATIONS, "1")
        notifPermissionLauncher.launch(permission)
    }

    private fun saveTimerSession(markSolved: Boolean) {
        val svc = timerService ?: return
        try {
            val msg = svc.saveCurrent(markSolved = markSolved)
            UiHelpers.hapticConfirm(timerSaveBtn)
            UiHelpers.toast(this, msg)
        } catch (e: Exception) {
            UiHelpers.toast(this, e.message ?: "Unable to save session")
        }
    }

    private fun selectTimerTarget(kind: String, key: String) {
        val svc = timerService
        if (svc == null) {
            UiHelpers.toast(this, "Timer service not ready yet")
            return
        }
        try {
            svc.selectTarget(kind, key)
            refreshTimerTopics()
            selectTab(Tab.TIMER)
        } catch (e: Exception) {
            UiHelpers.toast(this, e.message ?: "Pause and reset timer first")
        }
    }

    private fun renderTimerSnapshot(snap: TimerSnapshot) {
        val rawAccent = parseHexColorOrDefault(snap.color, UiHelpers.c(this, R.color.accent))
        val targetColor = if (snap.kind == KIND_PROBLEM) ratingColorInt(snap.problemRating) else rawAccent
        val targetVisualKey = "${snap.kind}:${snap.problemRating}:$targetColor"
        if (targetVisualKey != lastTimerVisualKey) {
            lastTimerVisualKey = targetVisualKey
            UiHelpers.unwrapGradient(targetAccentBar.background)?.setColor(targetColor)
            if (snap.kind == KIND_PROBLEM) {
                timerKindBadge.text = if (snap.problemRating > 0) "CF ${snap.problemRating}" else "CF PROBLEM"
                timerKindBadge.setTextColor(targetColor)
                UiHelpers.updatePillBg(
                    timerKindBadge,
                    Color.argb(40, Color.red(targetColor), Color.green(targetColor), Color.blue(targetColor)),
                )
                timerOpenCfBtn.visibility = View.VISIBLE
                timerSaveSolvedBtn.visibility = View.VISIBLE
            } else {
                timerKindBadge.text = "STUDY TOPIC"
                timerKindBadge.setTextColor(targetColor)
                UiHelpers.updatePillBg(
                    timerKindBadge,
                    Color.argb(40, Color.red(targetColor), Color.green(targetColor), Color.blue(targetColor)),
                )
                timerOpenCfBtn.visibility = View.GONE
                timerSaveSolvedBtn.visibility = View.GONE
            }
        }

        timerTargetTitle.text = snap.title
        timerTargetMeta.text = snap.category.ifEmpty { "Ready to focus" }
        timerBankedPill.text = "Total ${TimeFmt.formatDuration(snap.bankedMinutes)}"

        val isDown = snap.mode == "down"
        val overtime = snap.overtime && !snap.onBreak
        modeUpBtn.isEnabled = !snap.onBreak
        modeDownBtn.isEnabled = !snap.onBreak
        styleModeChip(modeUpBtn, !isDown)
        styleModeChip(modeDownBtn, isDown)
        countdownPresetRow.visibility = if (isDown && !snap.onBreak) View.VISIBLE else View.GONE
        presetBtns.forEach { (mins, btn) -> UiHelpers.styleChip(this, btn, snap.limitMin == mins) }
        val isCustomLimit = !presetBtns.containsKey(snap.limitMin)
        val customLabel = if (isCustomLimit) "${snap.limitMin}m" else "Custom"
        if (customPresetBtn.text != customLabel) customPresetBtn.text = customLabel
        UiHelpers.styleChip(this, customPresetBtn, isCustomLimit)

        timerClockText.text = snap.visibleClockText
        timerStateHint.text = when {
            snap.onBreak -> "ON BREAK"
            !snap.running && snap.totalMs > 0L -> "PAUSED"
            overtime -> "OVERTIME"
            snap.running && isDown -> "COUNTDOWN · ${snap.limitMin}m"
            snap.running -> "FOCUSING"
            else -> if (isDown) "${snap.limitMin}m COUNTDOWN" else "STOPWATCH"
        }
        timerStateHint.setTextColor(
            UiHelpers.c(
                this,
                when {
                    snap.onBreak -> R.color.copper
                    overtime -> R.color.red
                    snap.running -> R.color.accent
                    else -> R.color.ink_muted
                },
            ),
        )
        timerRingSubHint.text = when {
            snap.onBreak -> "Break running"
            snap.totalMs >= 30_000L -> {
                val m = ((snap.totalMs + 29_999L) / 60_000L).toInt().coerceAtLeast(1)
                "+${m}m ready"
            }
            snap.running -> "Tap ring to pause"
            else -> "30s min to save"
        }

        val ringFrac = if (snap.onBreak) {
            0f
        } else if (isDown) {
            snap.progress
        } else if (snap.totalMs > 0L) {
            ((snap.totalMs % 3_600_000L).toFloat() / 3_600_000f).coerceAtLeast(0.03f)
        } else {
            0f
        }
        timerRing.setState(ringFrac, rawAccent, overtime, running = snap.running, onBreak = snap.onBreak)

        val toggleVisualKey = when {
            snap.onBreak -> "break"
            snap.running -> "running"
            snap.totalMs > 0L -> "paused"
            else -> "ready"
        }
        if (toggleVisualKey != lastToggleVisualKey) {
            lastToggleVisualKey = toggleVisualKey
            when (toggleVisualKey) {
                "break" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(this, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "End Break",
                        R.drawable.ic_check,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(this, R.color.ink),
                    )
                }
                "running" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_amber)
                    val amberText = 0xFFFDE68A.toInt()
                    timerToggleBtn.setTextColor(amberText)
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Pause",
                        R.drawable.ic_pause,
                        iconSizeDp = 16,
                        tintColor = amberText,
                    )
                }
                "paused" -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(this, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Resume",
                        R.drawable.ic_play,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(this, R.color.ink),
                    )
                }
                else -> {
                    timerToggleBtn.setBackgroundResource(R.drawable.bg_btn_primary)
                    timerToggleBtn.setTextColor(UiHelpers.c(this, R.color.ink))
                    UiHelpers.setButtonContent(
                        timerToggleBtn,
                        "Start Focus",
                        R.drawable.ic_play,
                        iconSizeDp = 16,
                        tintColor = UiHelpers.c(this, R.color.ink),
                    )
                }
            }
        }
        takeBreakBtn.visibility = if (snap.onBreak) View.GONE else View.VISIBLE
        val count = snap.breaksToday.count
        if (count == 0 && !snap.onBreak) {
            breakTotalsText.visibility = View.GONE
        } else {
            breakTotalsText.visibility = View.VISIBLE
            val breaks = if (count == 1) "1 break" else "$count breaks"
            val breakSummary = "Today · $breaks · ${TimeFmt.formatClock(snap.breaksToday.durationMs)}"
            if (breakTotalsText.text != breakSummary) breakTotalsText.text = breakSummary
        }
        timerResetBtn.alpha = if (snap.totalMs > 0L || snap.running || snap.onBreak) 1f else 0.55f
        timerSaveBtn.alpha = if (snap.totalMs >= 30_000L) 1f else 0.55f

        navTimerLiveDot?.let { dot ->
            val live = snap.running || snap.onBreak
            dot.visibility = if (live) View.VISIBLE else View.GONE
            if (live) {
                val dotCol = UiHelpers.c(
                    this,
                    when {
                        snap.onBreak -> R.color.copper
                        overtime -> R.color.red
                        else -> R.color.green
                    },
                )
                (dot.background as? GradientDrawable)?.setColor(dotCol)
            }
        }
        renderLiveTimerBanner(snap)
        if (::problemAdapter.isInitialized) {
            problemAdapter.setActiveTimerTarget(
                if (snap.kind == KIND_PROBLEM) snap.key else "",
                snap.running,
            )
        }

        val targetKey = "${snap.kind}:${snap.key}"
        if (targetKey != lastRenderedTargetKey) {
            lastRenderedTargetKey = targetKey
            refreshTimerTopics()
        }
    }

    private fun renderLiveTimerBanner(snap: TimerSnapshot) {
        val show = (snap.running || snap.onBreak) && activeTab != Tab.TIMER
        if (!show) {
            liveTimerBanner.visibility = View.GONE
            return
        }
        liveTimerBanner.visibility = View.VISIBLE
        val stateKey = when {
            snap.onBreak -> "break"
            snap.overtime -> "overtime"
            else -> "focus"
        }
        if (stateKey != lastLiveBannerVisualKey) {
            lastLiveBannerVisualKey = stateKey
            val (fill, stroke, dotCol) = when (stateKey) {
                "break" -> Triple(Color.argb(34, 245, 158, 11), Color.argb(125, 245, 158, 11), UiHelpers.c(this, R.color.copper))
                "overtime" -> Triple(Color.argb(34, 239, 68, 68), Color.argb(125, 239, 68, 68), UiHelpers.c(this, R.color.red))
                else -> Triple(Color.argb(34, 34, 197, 94), Color.argb(125, 34, 197, 94), UiHelpers.c(this, R.color.green))
            }
            UiHelpers.unwrapGradient(liveTimerBanner.background)?.apply {
                setColor(fill)
                setStroke(UiHelpers.dp(this@MainActivity, 1), stroke)
            }
            (liveBannerDot.background as? GradientDrawable)?.setColor(dotCol)
            liveBannerClock.setTextColor(dotCol)
            liveBannerBtn.text = if (snap.onBreak) "End Break" else "Pause"
        }
        liveBannerTitle.text = if (snap.onBreak) "On Break · ${snap.title}" else snap.title
        liveBannerClock.text = snap.visibleClockText
    }

    private fun styleModeChip(v: TextView, selected: Boolean) {
        val isModeDrawable = v.getTag(R.id.tag_drawable_state) == "mode"
        if (isModeDrawable && v.getTag(R.id.tag_chip_selected) as? Boolean == selected) return
        v.setTag(R.id.tag_chip_selected, selected)
        v.setTextColor(UiHelpers.c(this, if (selected) R.color.ink else R.color.ink_muted))
        val fill = if (selected) UiHelpers.c(this, R.color.primary) else Color.TRANSPARENT
        val gd = if (isModeDrawable) UiHelpers.unwrapGradient(v.background) else null
        if (gd != null) {
            gd.setColor(fill)
        } else {
            v.setTag(R.id.tag_drawable_state, "mode")
            v.background = UiHelpers.makeRippleBg(fill, UiHelpers.dp(this, 9).toFloat())
        }
    }

    private fun refreshTimerTopics() {
        topicsListContainer.removeAllViews()
        val topics = db.listStudyTopics()
        if (topics.isEmpty()) {
            topicsListContainer.addView(
                UiHelpers.makeEmptyState(
                    this,
                    R.drawable.ic_nav_timer,
                    "No study topics yet",
                    "Tap New Topic to track algorithms, books, or systems study.",
                ),
            )
            return
        }
        topics.forEach { t ->
            val selected = latestTimer.kind == KIND_TOPIC && latestTimer.key == t.id
            val row = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                val p = UiHelpers.dp(this@MainActivity, 12)
                setPadding(p, p, p, p)
                isClickable = true
                isFocusable = true
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 8) }
                background = UiHelpers.makeRippleBg(
                    fillColor = UiHelpers.c(this@MainActivity, if (selected) R.color.surface_elevated else R.color.surface2),
                    cornerRadiusPx = UiHelpers.dp(this@MainActivity, 12).toFloat(),
                    strokeColor = UiHelpers.c(this@MainActivity, if (selected) R.color.accent else R.color.border),
                    strokeWidthPx = UiHelpers.dp(this@MainActivity, if (selected) 2 else 1),
                )
                setOnClickListener {
                    UiHelpers.hapticTick(this)
                    selectTimerTarget(KIND_TOPIC, t.id)
                }
            }
            val dot = UiHelpers.makeDot(this, parseHexColorOrDefault(t.color), sizeDp = 10)
            val textCol = LinearLayout(this).apply {
                orientation = LinearLayout.VERTICAL
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(this@MainActivity, 10)
                    marginEnd = UiHelpers.dp(this@MainActivity, 8)
                }
            }
            textCol.addView(UiHelpers.makeLabel(this, t.name, sizeSp = 14f, bold = true))
            textCol.addView(UiHelpers.makeLabel(this, t.category, sizeSp = 11.5f, colorRes = R.color.ink_muted))
            if (selected) {
                val activePill = UiHelpers.makePill(
                    this,
                    "Active",
                    Color.argb(40, 56, 189, 248),
                    UiHelpers.c(this, R.color.accent),
                    hPadDp = 7,
                    vPadDp = 2,
                ).apply {
                    textSize = 10f
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 6) }
                }
                row.addView(dot)
                row.addView(textCol)
                row.addView(activePill)
            } else {
                row.addView(dot)
                row.addView(textCol)
            }
            val timePill = UiHelpers.makeLabel(
                this,
                TimeFmt.formatDuration(t.totalMinutes),
                sizeSp = 12.5f,
                colorRes = if (selected) R.color.accent else R.color.ink_secondary,
                bold = true,
                tabular = true,
            ).apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 8) }
            }
            val editBtn = UiHelpers.makeIconButton(
                this,
                R.drawable.ic_edit,
                "Edit ${t.name}",
                bgRes = R.drawable.bg_btn_secondary,
                iconSizeDp = 16,
                tintColorRes = R.color.ink_secondary,
                sizeDp = 34,
            ) {
                Dialogs.showEditTopicDialog(
                    context = this,
                    topic = t,
                    onSave = { name, cat, colHex ->
                        db.updateTopic(t.id, name, cat, colHex)
                        timerService?.reloadFromDb()
                        refreshTimerTopics()
                        refreshTodayViews()
                        syncCoordinator.notifyLocalChange(fast = false)
                    },
                    onDelete = {
                        db.deleteTopic(t.id)
                        timerService?.reloadFromDb()
                        refreshTimerTopics()
                        refreshTodayViews()
                        syncCoordinator.notifyLocalChange(fast = false)
                    },
                )
            }
            row.addView(timePill)
            row.addView(editBtn)
            topicsListContainer.addView(row)
        }
    }

    // -------------------------------------------------------------------------
    // Today Tab
    // -------------------------------------------------------------------------

    private fun makeKpiHeader(dotColorRes: Int, title: String): LinearLayout = LinearLayout(this).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        addView(UiHelpers.makeDot(this@MainActivity, UiHelpers.c(this@MainActivity, dotColorRes), sizeDp = 7))
        addView(
            UiHelpers.makeLabel(this@MainActivity, title, sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true).apply {
                letterSpacing = 0.04f
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginStart = UiHelpers.dp(this@MainActivity, 6) }
            },
        )
    }

    private fun buildTodayTab(): View {
        val scroll = ScrollView(this)
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, UiHelpers.dp(this@MainActivity, 24))
        }

        // KPI Row 1: Studied Today & Problems Solved
        val kpiRow1 = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
        }
        val studiedCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStudiedVal = UiHelpers.makeLabel(this, "0m", sizeSp = 21f, bold = true, tabular = true)
        todayGoalSub = UiHelpers.makeLabel(this, "Goal 2h", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        todayGoalTrack = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            weightSum = 1f
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 6)).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 8)
            }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                setColor(UiHelpers.c(this@MainActivity, R.color.surface2))
            }
        }
        todayGoalFill = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 0f)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                setColor(UiHelpers.c(this@MainActivity, R.color.green))
            }
        }
        todayGoalTrack.addView(todayGoalFill)
        studiedCard.addView(makeKpiHeader(R.color.green, "STUDIED TODAY"))
        studiedCard.addView(UiHelpers.space(this, heightDp = 4))
        studiedCard.addView(todayStudiedVal)
        studiedCard.addView(todayGoalSub)
        studiedCard.addView(todayGoalTrack)

        val solvedCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todaySolvedVal = UiHelpers.makeLabel(this, "0 / 2", sizeSp = 21f, bold = true, tabular = true)
        todaySolvedSub = UiHelpers.makeLabel(this, "0 / 10 this week", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        todaySolvedTrack = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            weightSum = 1f
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 6)).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 8)
            }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                setColor(UiHelpers.c(this@MainActivity, R.color.surface2))
            }
        }
        todaySolvedFill = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 0f)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                setColor(UiHelpers.c(this@MainActivity, R.color.copper))
            }
        }
        todaySolvedTrack.addView(todaySolvedFill)
        solvedCard.addView(makeKpiHeader(R.color.copper, "PROBLEMS SOLVED"))
        solvedCard.addView(UiHelpers.space(this, heightDp = 4))
        solvedCard.addView(todaySolvedVal)
        solvedCard.addView(todaySolvedSub)
        solvedCard.addView(todaySolvedTrack)

        kpiRow1.addView(studiedCard)
        kpiRow1.addView(solvedCard)

        // KPI Row 2: Streaks & Queue health
        val kpiRow2 = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        val studyStreakCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStudyStreakVal = UiHelpers.makeLabel(this, "0d", sizeSp = 19f, bold = true, tabular = true)
        todayStudyStreakSub = UiHelpers.makeLabel(this, "Best 0d", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        studyStreakCard.addView(makeKpiHeader(R.color.accent, "STUDY STREAK"))
        studyStreakCard.addView(UiHelpers.space(this, heightDp = 4))
        studyStreakCard.addView(todayStudyStreakVal)
        studyStreakCard.addView(todayStudyStreakSub)

        val solveStreakCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todaySolveStreakVal = UiHelpers.makeLabel(this, "0d", sizeSp = 19f, bold = true, tabular = true)
        todaySolveStreakSub = UiHelpers.makeLabel(this, "0 pending", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        solveStreakCard.addView(makeKpiHeader(R.color.copper, "SOLVE STREAK"))
        solveStreakCard.addView(UiHelpers.space(this, heightDp = 4))
        solveStreakCard.addView(todaySolveStreakVal)
        solveStreakCard.addView(todaySolveStreakSub)

        kpiRow2.addView(studyStreakCard)
        kpiRow2.addView(solveStreakCard)

        // Breakdown card
        val breakdownCard = UiHelpers.makeCard(this, padDp = 14)
        val bHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val bTitle = UiHelpers.makeLabel(this, "Today's Breakdown", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val logStudyBtn = UiHelpers.makeButton(
            this,
            "Log Study",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            Dialogs.showLogStudyDialog(
                this,
                db.listStudyTopics(),
                db.listProblems(),
            ) { kind, refKey, title, cat, colHex, mins, notes, solved ->
                db.recordStudySession(
                    kindRaw = kind,
                    refKey = refKey,
                    title = title,
                    category = cat,
                    color = colHex,
                    studyDate = TimeFmt.todayLocalIso(),
                    minutes = mins,
                    notes = notes,
                    markSolved = solved,
                )
                refreshAllDataViews()
                timerService?.reloadFromDb()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this, "Logged ${TimeFmt.formatDuration(mins)}")
            }
        }
        bHdr.addView(bTitle)
        bHdr.addView(logStudyBtn)
        breakdownContainer = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        breakdownCard.addView(bHdr)
        breakdownCard.addView(UiHelpers.space(this, heightDp = 10))
        breakdownCard.addView(breakdownContainer)

        // 7-Day chart card
        val chartCard = UiHelpers.makeCard(this, padDp = 14)
        val chartHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val chartTitle = UiHelpers.makeLabel(this, "Last 7 Days", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        chartHdr.addView(chartTitle)
        chartHdr.addView(UiHelpers.makeDot(this, UiHelpers.c(this, R.color.copper), sizeDp = 8))
        chartHdr.addView(UiHelpers.makeLabel(this, " CF  ", sizeSp = 11f, colorRes = R.color.ink_secondary))
        chartHdr.addView(UiHelpers.makeDot(this, UiHelpers.c(this, R.color.accent), sizeDp = 8))
        chartHdr.addView(UiHelpers.makeLabel(this, " Study", sizeSp = 11f, colorRes = R.color.ink_secondary))

        sevenDayDetailText = UiHelpers.makeLabel(
            this,
            "Tap any bar for details",
            sizeSp = 11.5f,
            colorRes = R.color.ink_muted,
            tabular = true,
        ).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 4) }
        }

        sevenDayChart = SevenDayChartView(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                UiHelpers.dp(this@MainActivity, 174),
            )
            onDaySelected = { day ->
                UiHelpers.hapticTick(this)
                if (day == null) {
                    sevenDayDetailText.text = "Tap any bar for details"
                    sevenDayDetailText.setTextColor(UiHelpers.c(this@MainActivity, R.color.ink_muted))
                } else {
                    val parts = buildString {
                        append("${day.label} · ${TimeFmt.formatDuration(day.totalMinutes)}")
                        if (day.totalMinutes > 0) {
                            append(" (CF ${TimeFmt.formatDuration(day.cfMinutes)} · Study ${TimeFmt.formatDuration(day.customMinutes)})")
                        }
                        if (day.solvedCount > 0) {
                            append(" · ${day.solvedCount} solved")
                        }
                    }
                    sevenDayDetailText.text = parts
                    sevenDayDetailText.setTextColor(UiHelpers.c(this@MainActivity, R.color.ink_secondary))
                }
            }
        }
        chartCard.addView(chartHdr)
        chartCard.addView(sevenDayDetailText)
        chartCard.addView(UiHelpers.space(this, heightDp = 6))
        chartCard.addView(sevenDayChart)

        // Recent Sessions card
        val sessionsCard = UiHelpers.makeCard(this, padDp = 14)
        sessionsCard.addView(UiHelpers.makeLabel(this, "Recent Sessions", sizeSp = 15f, bold = true))
        sessionsCard.addView(UiHelpers.space(this, heightDp = 10))
        sessionsContainer = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
        sessionsCard.addView(sessionsContainer)

        col.addView(kpiRow1)
        col.addView(kpiRow2)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(breakdownCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(chartCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(sessionsCard)
        scroll.addView(col)
        return scroll
    }

    private fun refreshTodayViews() {
        val stats = db.computeStats()
        todayStudiedVal.text = TimeFmt.formatDuration(stats.studiedTodayMin)
        val goalMin = stats.goalStudyMin.coerceAtLeast(15)
        val studyPct = ((stats.studiedTodayMin.toFloat() / goalMin.toFloat()) * 100f).toInt().coerceIn(0, 999)
        todayGoalSub.text = "Goal ${TimeFmt.formatDuration(goalMin)} ($studyPct%)"
        todayGoalSub.setTextColor(
            UiHelpers.c(this, if (stats.studiedTodayMin >= goalMin) R.color.green else R.color.ink_secondary),
        )
        val studyRatio = stats.studiedTodayMin.toFloat() / goalMin.toFloat()
        (todayGoalFill.layoutParams as LinearLayout.LayoutParams).weight =
            if (studyRatio > 0f) studyRatio.coerceIn(0.03f, 1f) else 0f
        todayGoalFill.requestLayout()

        todaySolvedVal.text = "${stats.solvedToday} / ${stats.goalDay}"
        todaySolvedSub.text = "${stats.solvedWeek} / ${stats.goalWeek} this week"
        todaySolvedSub.setTextColor(
            UiHelpers.c(this, if (stats.solvedToday >= stats.goalDay) R.color.green else R.color.ink_secondary),
        )
        val solvedRatio = stats.solvedToday.toFloat() / stats.goalDay.coerceAtLeast(1).toFloat()
        (todaySolvedFill.layoutParams as LinearLayout.LayoutParams).weight =
            if (solvedRatio > 0f) solvedRatio.coerceIn(0.03f, 1f) else 0f
        todaySolvedFill.requestLayout()

        todayStudyStreakVal.text = "${stats.studyStreak}d"
        todayStudyStreakSub.text = "Best ${stats.bestStudyStreak}d · ${TimeFmt.formatDuration(stats.studiedWeekMin)} wk"
        todaySolveStreakVal.text = "${stats.solveStreak}d"
        val dueSummary = stats.dueTodayCount + stats.overdueCount
        todaySolveStreakSub.text = "${stats.pendingCount} pending · $dueSummary due"

        updateQueueDueBadge(dueSummary, stats.overdueCount)

        breakdownContainer.removeAllViews()
        if (stats.todayBreakdown.isEmpty()) {
            breakdownContainer.addView(
                UiHelpers.makeEmptyState(
                    this,
                    R.drawable.ic_nav_today,
                    "No study logged today",
                    "Start a focus timer or tap Log Study to record progress.",
                ),
            )
        } else {
            val maxMin = stats.todayBreakdown.maxOfOrNull { it.minutes }?.coerceAtLeast(1) ?: 1
            stats.todayBreakdown.forEach { cat ->
                val row = LinearLayout(this).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 10) }
                }
                val top = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
                val dot = UiHelpers.makeDot(this, parseHexColorOrDefault(cat.color), sizeDp = 8)
                val label = UiHelpers.makeLabel(this, cat.label, sizeSp = 13f, bold = true).apply {
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginStart = UiHelpers.dp(this@MainActivity, 8)
                    }
                }
                val valTxt = UiHelpers.makeLabel(
                    this,
                    "${TimeFmt.formatDuration(cat.minutes)} (${cat.percent.toInt()}%)",
                    sizeSp = 12f,
                    colorRes = R.color.ink_secondary,
                    tabular = true,
                )
                top.addView(dot)
                top.addView(label)
                top.addView(valTxt)

                val track = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    weightSum = 1f
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        UiHelpers.dp(this@MainActivity, 6),
                    ).apply { topMargin = UiHelpers.dp(this@MainActivity, 5) }
                    background = GradientDrawable().apply {
                        cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                        setColor(UiHelpers.c(this@MainActivity, R.color.surface2))
                    }
                }
                val fill = View(this).apply {
                    val w = (cat.minutes.toFloat() / maxMin.toFloat()).coerceIn(0.04f, 1f)
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, w)
                    background = GradientDrawable().apply {
                        cornerRadius = UiHelpers.dp(this@MainActivity, 99).toFloat()
                        setColor(parseHexColorOrDefault(cat.color))
                    }
                }
                track.addView(fill)
                row.addView(top)
                row.addView(track)
                breakdownContainer.addView(row)
            }
        }

        sevenDayChart.setData(stats.last7Days, stats.goalStudyMin)
        sevenDayDetailText.text = "Tap any bar for details"
        sevenDayDetailText.setTextColor(UiHelpers.c(this, R.color.ink_muted))

        sessionsContainer.removeAllViews()
        if (stats.recentSessions.isEmpty()) {
            sessionsContainer.addView(
                UiHelpers.makeEmptyState(
                    this,
                    R.drawable.ic_nav_queue,
                    "No recent sessions",
                    "Saved focus timers and manual study logs will appear here.",
                ),
            )
        } else {
            stats.recentSessions.forEach { s ->
                val row = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    val p = UiHelpers.dp(this@MainActivity, 11)
                    setPadding(p, p, p, p)
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 8) }
                    setBackgroundResource(R.drawable.bg_surface2)
                }
                val dot = UiHelpers.makeDot(this, parseHexColorOrDefault(s.color), sizeDp = 9)
                val info = LinearLayout(this).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginStart = UiHelpers.dp(this@MainActivity, 10)
                        marginEnd = UiHelpers.dp(this@MainActivity, 8)
                    }
                }
                info.addView(
                    UiHelpers.makeLabel(this, s.title, sizeSp = 13.5f, bold = true).apply {
                        maxLines = 1
                        ellipsize = TextUtils.TruncateAt.END
                    },
                )
                val relDate = TimeFmt.formatRelativeDate(s.studyDate)
                info.addView(
                    UiHelpers.makeLabel(
                        this,
                        "$relDate · ${s.category}",
                        sizeSp = 11.5f,
                        colorRes = R.color.ink_muted,
                    ),
                )
                if (s.notes.isNotEmpty()) {
                    info.addView(
                        UiHelpers.makeLabel(this, s.notes, sizeSp = 11.5f, colorRes = R.color.ink_secondary).apply {
                            maxLines = 2
                            ellipsize = TextUtils.TruncateAt.END
                            layoutParams = LinearLayout.LayoutParams(
                                ViewGroup.LayoutParams.MATCH_PARENT,
                                ViewGroup.LayoutParams.WRAP_CONTENT,
                            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 2) }
                        },
                    )
                }

                val dur = UiHelpers.makePill(
                    this,
                    TimeFmt.formatDuration(s.minutes),
                    Color.argb(34, 56, 189, 248),
                    UiHelpers.c(this, R.color.accent),
                    hPadDp = 8,
                    vPadDp = 3,
                ).apply {
                    fontFeatureSettings = "tnum"
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 8) }
                }

                val confirming = pendingDeleteSessionId == s.clientId
                val delView: View = if (confirming) {
                    UiHelpers.makeButton(this, "Confirm", R.drawable.bg_btn_danger, compact = true) {
                        mainHandler.removeCallbacks(clearDeleteConfirm)
                        pendingDeleteSessionId = null
                        db.deleteStudySession(s.clientId)
                        refreshAllDataViews()
                        timerService?.reloadFromDb()
                        syncCoordinator.notifyLocalChange(fast = false)
                    }.apply {
                        minimumHeight = UiHelpers.dp(this@MainActivity, 32)
                        setPadding(UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 5), UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 5))
                        textSize = 11.5f
                    }
                } else {
                    UiHelpers.makeIconButton(
                        this,
                        R.drawable.ic_close,
                        "Delete session",
                        bgRes = R.drawable.bg_btn_secondary,
                        iconSizeDp = 15,
                        tintColorRes = R.color.ink_muted,
                        sizeDp = 32,
                    ) {
                        UiHelpers.hapticTick(sessionsContainer)
                        pendingDeleteSessionId = s.clientId
                        mainHandler.removeCallbacks(clearDeleteConfirm)
                        mainHandler.postDelayed(clearDeleteConfirm, 3000L)
                        refreshTodayViews()
                    }
                }
                row.addView(dot)
                row.addView(info)
                row.addView(dur)
                row.addView(delView)
                sessionsContainer.addView(row)
            }
        }
    }

    private fun updateQueueDueBadge(dueCount: Int, overdueCount: Int) {
        val badge = navQueueDueBadge ?: return
        if (dueCount <= 0) {
            badge.visibility = View.GONE
            return
        }
        badge.visibility = View.VISIBLE
        badge.text = if (dueCount > 99) "99+" else "$dueCount"
        (badge.background as? GradientDrawable)?.setColor(
            UiHelpers.c(this, if (overdueCount > 0) R.color.red else R.color.copper),
        )
    }

    // -------------------------------------------------------------------------
    // Queue Tab
    // -------------------------------------------------------------------------

    private fun buildQueueTab(): View {
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, 0)
        }

        // Quick CF setup banner shown when no handle is configured
        queueQuickSetupCard = UiHelpers.makeCard(this, padDp = 12).apply {
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        queueQuickHandleInput = UiHelpers.makeInput(this, "Codeforces handle (e.g. tourist)")
        val quickFetchRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 8) }
        }
        queueQuickHandleInput.layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.4f).apply {
            marginEnd = UiHelpers.dp(this@MainActivity, 8)
        }
        val fetchBtn = UiHelpers.makeButton(
            this,
            "Fetch",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 14,
        ) {
            val h = queueQuickHandleInput.text.toString().trim()
            if (h.isEmpty()) {
                UiHelpers.toast(this, "Enter your Codeforces handle")
            } else {
                val cur = db.getSettings()
                db.saveSettings(cur.copy(handle = h))
                syncCoordinator.notifyLocalChange(fast = false)
                onSyncCodeforcesNow()
            }
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f) }
        quickFetchRow.addView(queueQuickHandleInput)
        quickFetchRow.addView(fetchBtn)
        queueQuickSetupCard.addView(UiHelpers.makeLabel(this, "Standalone Codeforces Setup", sizeSp = 14f, bold = true))
        queueQuickSetupCard.addView(
            UiHelpers.makeLabel(
                this,
                "Enter your handle to sync problems & deadlines directly on your phone (or configure full filters in Settings).",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        queueQuickSetupCard.addView(quickFetchRow)

        // Action row: Sync CF, Add, Replan
        val actionsRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        queueSyncCfBtn = UiHelpers.makeButton(
            this,
            "Sync CF",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 15,
        ) {
            if (db.getSettings().handle.isBlank()) {
                selectTab(Tab.SETTINGS)
                UiHelpers.toast(this, "Set your Codeforces handle first")
            } else {
                onSyncCodeforcesNow()
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.2f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 7)
            }
        }
        val addProbBtn = UiHelpers.makeButton(
            this,
            "Add",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            Dialogs.showAddProblemDialog(this) { raw, deadline, notes ->
                lifecycleScope.launch {
                    val res = runCatching { cfSync.addProblemByInput(raw, notes, deadline) }
                    if (res.isSuccess) {
                        val added = res.getOrThrow()
                        refreshAllDataViews()
                        syncCoordinator.notifyLocalChange(fast = false)
                        UiHelpers.toast(this@MainActivity, "Added ${added.key}")
                    } else {
                        UiHelpers.toast(this@MainActivity, res.exceptionOrNull()?.message ?: "Unable to add problem")
                    }
                }
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 7)
            }
        }
        val replanBtn = UiHelpers.makeButton(
            this,
            "Replan",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_calendar,
            iconSizeDp = 14,
        ) {
            onReplanDeadlines(ProblemPlanner.ScheduleMode.ALL)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.95f)
        }
        actionsRow.addView(queueSyncCfBtn)
        actionsRow.addView(addProbBtn)
        actionsRow.addView(replanBtn)

        // Search input box with icon + clear button
        val searchBoxDrawable = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(this@MainActivity, 11).toFloat()
            setColor(UiHelpers.c(this@MainActivity, R.color.surface2))
            setStroke(UiHelpers.dp(this@MainActivity, 1), UiHelpers.c(this@MainActivity, R.color.border))
        }
        queueSearchBox = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background = searchBoxDrawable
            setPadding(UiHelpers.dp(this@MainActivity, 11), 0, UiHelpers.dp(this@MainActivity, 6), 0)
            minimumHeight = UiHelpers.dp(this@MainActivity, 44)
        }
        val searchIcon = UiHelpers.makeIcon(
            this,
            R.drawable.ic_search,
            sizeDp = 18,
            tintColor = UiHelpers.c(this, R.color.ink_muted),
        )
        val searchInput = EditText(this).apply {
            hint = "Search key, problem, contest..."
            isSingleLine = true
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            textSize = 14f
            setTextColor(UiHelpers.c(this@MainActivity, R.color.ink))
            setHintTextColor(UiHelpers.c(this@MainActivity, R.color.ink_muted))
            background = null
            setPadding(UiHelpers.dp(this@MainActivity, 8), UiHelpers.dp(this@MainActivity, 10), UiHelpers.dp(this@MainActivity, 6), UiHelpers.dp(this@MainActivity, 10))
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            setOnFocusChangeListener { _, hasFocus ->
                searchBoxDrawable.setStroke(
                    UiHelpers.dp(this@MainActivity, if (hasFocus) 2 else 1),
                    UiHelpers.c(this@MainActivity, if (hasFocus) R.color.accent else R.color.border),
                )
            }
        }
        queueSearchClearBtn = UiHelpers.makeIconButton(
            this,
            R.drawable.ic_close,
            "Clear search",
            bgRes = R.drawable.bg_btn_secondary,
            iconSizeDp = 14,
            tintColorRes = R.color.ink_muted,
            sizeDp = 28,
        ) {
            searchInput.setText("")
        }.apply {
            visibility = View.GONE
        }
        searchInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) = Unit
            override fun afterTextChanged(s: Editable?) {
                queueQuery = s?.toString()?.trim().orEmpty()
                queueSearchClearBtn.visibility = if (queueQuery.isNotEmpty()) View.VISIBLE else View.GONE
                refreshQueueList()
            }
        })
        queueSearchBox.addView(searchIcon)
        queueSearchBox.addView(searchInput)
        queueSearchBox.addView(queueSearchClearBtn)

        // Scrollable filter chips row
        val filterChipsRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val filterScroll = HorizontalScrollView(this).apply {
            isHorizontalScrollBarEnabled = false
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
            addView(filterChipsRow)
        }
        listOf(
            QueueFilter.PENDING to "Pending",
            QueueFilter.DUE to "Due",
            QueueFilter.SOLVED to "Solved",
            QueueFilter.ALL to "All",
        ).forEach { (flt, title) ->
            val btn = UiHelpers.makeButton(this, title, R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(filterChipsRow)
                queueFilter = flt
                refreshQueueList()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 6) }
            }
            queueFilterBtns[flt] = btn
            filterChipsRow.addView(btn)
        }

        // Meta count + Sort bar
        val metaSortBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 8)
                bottomMargin = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        queueCountBadge = UiHelpers.makeLabel(this, "0 problems", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        queueSortBtn = UiHelpers.makeButton(this, sortLabel(queueSort), R.drawable.bg_btn_secondary, compact = true) {
            showSortPopup()
        }.apply {
            UiHelpers.setTrailingIcon(this, R.drawable.ic_chevron_down, sizeDp = 16, tintColor = UiHelpers.c(this@MainActivity, R.color.ink_secondary), padDp = 4)
        }
        metaSortBar.addView(queueCountBadge)
        metaSortBar.addView(queueSortBtn)

        problemAdapter = ProblemAdapter(
            onOpenDetail = { p -> openProblemDetail(p) },
            onCycleStatus = { p, anchor -> showStatusPopup(p, anchor) },
            onStartTimer = { p -> selectTimerTarget(KIND_PROBLEM, p.key) },
            onOpenBrowser = { p ->
                UiHelpers.openExternalUrl(this, p.problemUrl.ifEmpty { cfProblemUrl(p.contestId, p.index) })
            },
        )
        queueRecycler = RecyclerView(this).apply {
            layoutManager = LinearLayoutManager(this@MainActivity)
            adapter = problemAdapter
            clipToPadding = false
            setPadding(0, 0, 0, UiHelpers.dp(this@MainActivity, 16))
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        queueEmptyContainer = UiHelpers.makeEmptyState(
            this,
            R.drawable.ic_nav_queue,
            "No matching problems",
            "Tap Sync CF or Add, or connect Google Drive in Settings.",
        ).apply {
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }

        root.addView(queueQuickSetupCard)
        root.addView(actionsRow)
        root.addView(queueSearchBox)
        root.addView(filterScroll)
        root.addView(metaSortBar)
        root.addView(queueEmptyContainer)
        root.addView(queueRecycler)
        return root
    }

    private fun openProblemDetail(p: Problem) {
        Dialogs.showProblemDetailDialog(
            context = this,
            problem = p,
            onSave = { notes, deadline, status ->
                db.updateProblemDetails(p.key, notes, deadline, status)
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this, "Updated ${p.key}")
            },
            onStartTimer = { selectTimerTarget(KIND_PROBLEM, p.key) },
            onOpenCf = { UiHelpers.openExternalUrl(this, p.problemUrl.ifEmpty { cfProblemUrl(p.contestId, p.index) }) },
            onDelete = {
                db.deleteProblem(p.key)
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this, "Deleted ${p.key}")
            },
        )
    }

    private fun showStatusPopup(problem: Problem, anchor: View) {
        val menu = PopupMenu(this, anchor)
        val statuses = listOf(STATUS_TODO, STATUS_DOING, STATUS_SOLVED, STATUS_SKIPPED)
        statuses.forEachIndexed { i, s ->
            val title = if (s == problem.status) "✓ $s" else s
            menu.menu.add(0, i, i, title)
        }
        menu.setOnMenuItemClickListener { item ->
            db.updateProblemStatus(problem.key, statuses[item.itemId])
            refreshQueueList()
            refreshTodayViews()
            syncCoordinator.notifyLocalChange(fast = false)
            true
        }
        menu.show()
    }

    private fun sortLabel(sort: String): String = when (sort) {
        SORT_DEADLINE -> "Deadline"
        SORT_RATING_ASC -> "Rating ↑"
        SORT_RATING_DESC -> "Rating ↓"
        SORT_NEWEST -> "Newest"
        else -> "Priority"
    }

    private fun showSortPopup() {
        val opts = listOf(
            SORT_PRIORITY to "Priority",
            SORT_DEADLINE to "Deadline",
            SORT_RATING_ASC to "Rating ↑",
            SORT_RATING_DESC to "Rating ↓",
            SORT_NEWEST to "Newest Contest",
        )
        val menu = PopupMenu(this, queueSortBtn)
        opts.forEachIndexed { i, (key, label) ->
            menu.menu.add(0, i, i, if (key == queueSort) "✓ $label" else label)
        }
        menu.setOnMenuItemClickListener { item ->
            queueSort = opts[item.itemId].first
            refreshQueueList()
            true
        }
        menu.show()
    }

    private fun refreshQueueList() {
        val cfg = db.getSettings()
        queueQuickSetupCard.visibility = if (cfg.handle.isBlank()) View.VISIBLE else View.GONE
        queueSyncCfBtn.isEnabled = !cfSyncBusy
        UiHelpers.setButtonContent(
            queueSyncCfBtn,
            if (cfSyncBusy) "Syncing…" else "Sync CF",
            R.drawable.ic_sync,
            iconSizeDp = 15,
            tintColor = UiHelpers.c(this, R.color.ink),
        )

        val all = db.listProblems(queueSort)
        val todayStr = LocalDate.now().toString()
        val pendingCount = all.count { it.status == STATUS_TODO || it.status == STATUS_DOING }
        val dueCount = all.count {
            (it.status == STATUS_TODO || it.status == STATUS_DOING) &&
                it.deadline.isNotEmpty() && it.deadline <= todayStr
        }
        val overdueCount = all.count {
            (it.status == STATUS_TODO || it.status == STATUS_DOING) &&
                it.deadline.isNotEmpty() && it.deadline < todayStr
        }
        val solvedCount = all.count { it.status == STATUS_SOLVED }
        updateQueueDueBadge(dueCount, overdueCount)

        queueFilterBtns[QueueFilter.PENDING]?.text = "Pending · $pendingCount"
        queueFilterBtns[QueueFilter.DUE]?.text = "Due · $dueCount"
        queueFilterBtns[QueueFilter.SOLVED]?.text = "Solved · $solvedCount"
        queueFilterBtns[QueueFilter.ALL]?.text = "All · ${all.size}"
        queueFilterBtns.forEach { (flt, btn) -> UiHelpers.styleChip(this, btn, flt == queueFilter) }

        queueSortBtn.text = sortLabel(queueSort)
        UiHelpers.setTrailingIcon(
            queueSortBtn,
            R.drawable.ic_chevron_down,
            sizeDp = 16,
            tintColor = UiHelpers.c(this, R.color.ink_secondary),
            padDp = 4,
        )

        val q = queueQuery.lowercase()
        val filtered = all.filter { p ->
            val isPending = p.status == STATUS_TODO || p.status == STATUS_DOING
            val matchesTab = when (queueFilter) {
                QueueFilter.PENDING -> isPending
                QueueFilter.DUE -> isPending && p.deadline.isNotEmpty() && p.deadline <= todayStr
                QueueFilter.SOLVED -> p.status == STATUS_SOLVED
                QueueFilter.ALL -> true
            }
            val matchesQuery = q.isEmpty() ||
                p.key.lowercase().contains(q) ||
                p.index.lowercase().contains(q) ||
                p.name.lowercase().contains(q) ||
                p.contestName.lowercase().contains(q)
            matchesTab && matchesQuery
        }
        problemAdapter.setActiveTimerTarget(
            if (latestTimer.kind == KIND_PROBLEM) latestTimer.key else "",
            latestTimer.running,
        )
        problemAdapter.submitList(filtered)
        val unit = if (filtered.size == 1) "problem" else "problems"
        queueCountBadge.text = if (q.isNotEmpty()) "${filtered.size} matching" else "${filtered.size} $unit"
        val isEmpty = filtered.isEmpty()
        queueEmptyContainer.visibility = if (isEmpty) View.VISIBLE else View.GONE
        queueRecycler.visibility = if (isEmpty) View.GONE else View.VISIBLE
    }

    // -------------------------------------------------------------------------
    // Google Drive
    // -------------------------------------------------------------------------

    override fun onSignInGooglePlay() {
        settingsTabView.setDriveStatusLine("Starting Google sign-in…")
        lifecycleScope.launch {
            val res = runCatching {
                when (val outcome = cloudSync.beginPlayServicesConnect(this@MainActivity)) {
                    is PlayAuthOutcome.NeedsConsent -> {
                        googleConsentLauncher.launch(IntentSenderRequest.Builder(outcome.pendingIntent).build())
                        null
                    }
                    is PlayAuthOutcome.Token -> cloudSync.completePlayServicesConnect(outcome.accessToken)
                }
            }
            if (res.isFailure) {
                val msg = res.exceptionOrNull()?.message ?: "Google Play sign-in unavailable on this build/device (use Custom OAuth below for unsigned dev builds)."
                settingsTabView.setDriveStatusLine(msg)
                UiHelpers.toast(this@MainActivity, "Play Auth failed — check SHA-1 or use Custom OAuth")
            } else if (res.getOrNull() != null) {
                timerService?.reloadFromDb()
                syncCoordinator.refreshConnection()
                refreshAllDataViews()
                UiHelpers.toast(this@MainActivity, "Google Drive connected")
            }
        }
    }

    override fun onSignInGoogleCustom(clientId: String, clientSecret: String) {
        settingsTabView.setDriveStatusLine("Opening browser sign-in…")
        lifecycleScope.launch {
            val res = runCatching {
                cloudSync.connectGoogleDriveCustomOAuth(this@MainActivity, clientId, clientSecret)
            }
            if (res.isSuccess) {
                timerService?.reloadFromDb()
                syncCoordinator.refreshConnection()
                refreshAllDataViews()
                UiHelpers.toast(this@MainActivity, "Google Drive connected")
            } else {
                val msg = res.exceptionOrNull()?.message ?: "Custom OAuth failed"
                settingsTabView.setDriveStatusLine(msg)
                UiHelpers.toast(this@MainActivity, msg)
            }
        }
    }

    override fun onSyncDriveNow() = runDriveSyncManual()

    override fun onDisconnectDrive() {
        lifecycleScope.launch {
            cloudSync.disconnectGoogleDrive()
            syncCoordinator.refreshConnection()
            refreshSyncViews()
            UiHelpers.toast(this@MainActivity, "Disconnected Google Drive")
        }
    }

    private fun runDriveSyncManual() {
        settingsTabView.setDriveStatusLine("Syncing with Google Drive…")
        lifecycleScope.launch {
            val res = runCatching { syncCoordinator.syncDriveNow(pollOnly = false) }
            if (res.isSuccess) {
                val out = res.getOrThrow()
                settingsTabView.setDriveStatusLine(out.summary)
                UiHelpers.toast(this@MainActivity, out.summary)
            } else {
                val msg = res.exceptionOrNull()?.message ?: "Google Drive sync failed"
                settingsTabView.setDriveStatusLine(msg)
                UiHelpers.toast(this@MainActivity, msg)
            }
        }
    }

    // -------------------------------------------------------------------------
    // SettingsTabView.Callbacks & Standalone Codeforces Actions
    // -------------------------------------------------------------------------

    override fun onSaveSettings(settings: SyncSettings, autoSyncOnLaunch: Boolean) {
        db.saveSettings(settings)
        db.setMeta("auto_sync_cf_launch", if (autoSyncOnLaunch) "1" else "0")
        refreshAllDataViews()
        syncCoordinator.notifyLocalChange(fast = false)
        UiHelpers.toast(this, "Settings saved")
    }

    override fun onSyncCodeforcesNow() {
        if (cfSyncBusy) return
        cfSyncBusy = true
        refreshQueueList()
        refreshSettingsViews()
        lifecycleScope.launch {
            val res = runCatching {
                cfSync.syncNow { _, msg ->
                    mainHandler.post { settingsTabView.setCfProgress(msg) }
                }
            }
            cfSyncBusy = false
            if (res.isSuccess) {
                val out = res.getOrThrow()
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this@MainActivity, out.summary)
            } else {
                refreshQueueList()
                refreshSettingsViews()
                val err = res.exceptionOrNull()?.message ?: "Codeforces sync failed"
                settingsTabView.setCfProgress(err)
                UiHelpers.toast(this@MainActivity, err)
            }
        }
    }

    override fun onReplanDeadlines(mode: ProblemPlanner.ScheduleMode) {
        val cfg = db.getSettings()
        val count = db.scheduleDeadlines(cfg, cfg.shuffleSeed, mode)
        refreshAllDataViews()
        syncCoordinator.notifyLocalChange(fast = false)
        UiHelpers.toast(this, if (count > 0) "Scheduled $count problem deadlines" else "Queue deadlines up to date")
    }

    override fun onReshuffleSeed() {
        val cfg = db.getSettings()
        val newSeed = UUID.randomUUID().toString().replace("-", "").take(10)
        val next = cfg.copy(planOrder = PLAN_ORDER_RANDOM, shuffleSeed = newSeed)
        db.saveSettings(next)
        val count = db.scheduleDeadlines(next, newSeed, ProblemPlanner.ScheduleMode.ALL)
        refreshAllDataViews()
        syncCoordinator.notifyLocalChange(fast = false)
        UiHelpers.toast(this, "Reshuffled order ($count deadlines updated)")
    }

    override fun onToggleSound(enabled: Boolean) {
        db.setMeta("sound_enabled", if (enabled) "1" else "0")
    }

    override fun onTogglePill(enabled: Boolean) {
        if (enabled && !GlassPillOverlay.canDrawOverlays(this)) {
            pendingOverlayEnable = true
            val pkgUri = android.net.Uri.parse("package:$packageName")
            val opened = runCatching {
                startActivity(Intent(android.provider.Settings.ACTION_MANAGE_OVERLAY_PERMISSION, pkgUri))
            }.isSuccess || runCatching {
                startActivity(Intent(android.provider.Settings.ACTION_MANAGE_OVERLAY_PERMISSION))
            }.isSuccess
            if (!opened) {
                pendingOverlayEnable = false
                UiHelpers.toast(this, "Enable Display over other apps in Android Settings")
            }
            refreshSettingsViews()
            refreshTimerPillButton()
            return
        }
        db.setMeta(GlassPillOverlay.META_ENABLED, if (enabled) "1" else "0")
        timerService?.refreshOverlaySettings()
        refreshTimerPillButton()
        refreshSettingsViews()
    }

    override fun onResetPillPosition() {
        db.updateMeta(
            GlassPillOverlay.META_CUSTOM_X to null,
            GlassPillOverlay.META_CUSTOM_Y to null,
        )
        timerService?.refreshOverlaySettings()
        UiHelpers.toast(this, "Glass Pill reset below the camera")
    }

    override fun onOpenTimerNotificationSettings() {
        val settings = Intent(android.provider.Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS).apply {
            putExtra(android.provider.Settings.EXTRA_APP_PACKAGE, packageName)
            putExtra(android.provider.Settings.EXTRA_CHANNEL_ID, TimerService.CH_TIMER_BACKGROUND)
        }
        runCatching { startActivity(settings) }.onFailure {
            UiHelpers.toast(this, "Open Copperlit's notification settings in Android")
        }
    }

    override fun onTogglePillClickThrough(enabled: Boolean) {
        db.setMeta(GlassPillOverlay.META_CLICK_THROUGH, if (enabled) "1" else "0")
        timerService?.refreshOverlaySettings()
    }

    override fun onTogglePillWhenPaused(enabled: Boolean) {
        db.setMeta(GlassPillOverlay.META_WHEN_PAUSED, if (enabled) "1" else "0")
        timerService?.refreshOverlaySettings()
    }

    override fun onOpenAmbientMode() {
        startActivity(Intent(this, FocusAmbientActivity::class.java))
    }

    private fun refreshTimerPillButton() {
        val active = db.getMeta(GlassPillOverlay.META_ENABLED) == "1" && GlassPillOverlay.canDrawOverlays(this)
        UiHelpers.styleChip(this, timerPillBtn, active)
        UiHelpers.setButtonContent(
            timerPillBtn,
            if (active) "Glass Pill: On" else "Glass Pill: Off",
            R.drawable.ic_pill,
            iconSizeDp = 15,
            tintColor = UiHelpers.c(this, if (active) R.color.ink else R.color.ink_secondary),
        )
    }

    override fun onExportJson() = exportJsonLauncher.launch("copperlit-backup-${TimeFmt.todayLocalIso()}.json")
    override fun onImportJson() = importJsonLauncher.launch(arrayOf("application/json", "*/*"))
    override fun onExportCsv() = exportCsvLauncher.launch("copperlit-problems-${TimeFmt.todayLocalIso()}.csv")
    override fun onImportCsv() = importCsvLauncher.launch(arrayOf("text/csv", "text/comma-separated-values", "*/*"))

    private fun maybeAutoSyncCodeforcesOnLaunch() {
        if (launchCfChecked || cfSyncBusy) return
        val cfg = db.getSettings()
        if (cfg.handle.isBlank()) return
        if (db.getMeta("auto_sync_cf_launch") == "0") return
        val lastAtMs = TimeFmt.parseInstantMs(db.getMeta("last_cf_sync_at")) ?: 0L
        if (System.currentTimeMillis() - lastAtMs < 15 * 60_000L) return
        launchCfChecked = true
        onSyncCodeforcesNow()
    }

    // -------------------------------------------------------------------------
    // View Refresh Helpers
    // -------------------------------------------------------------------------

    private fun refreshSyncBadge(label: String, colorRes: Int) {
        val fg = UiHelpers.c(this, colorRes)
        headerSyncBadge.text = label
        headerSyncBadge.setTextColor(fg)
        (headerSyncDot.background as? GradientDrawable)?.setColor(fg)
        UiHelpers.updatePillBg(
            headerSyncPill,
            Color.argb(38, Color.red(fg), Color.green(fg), Color.blue(fg)),
        )
    }

    private fun refreshSyncViews() {
        settingsTabView.bindDrive(cloudSync.getStatus())
    }

    private fun refreshSettingsViews() {
        settingsTabView.bind(
            cfg = db.getSettings(),
            lastCfAt = db.getMeta("last_cf_sync_at"),
            lastCfSummary = db.getMeta("last_cf_sync_summary"),
            autoSyncOnLaunch = db.getMeta("auto_sync_cf_launch") != "0",
            soundEnabled = db.getMeta("sound_enabled") != "0",
            cfBusy = cfSyncBusy,
            pillEnabled = db.getMeta(GlassPillOverlay.META_ENABLED) == "1",
            overlayGranted = GlassPillOverlay.canDrawOverlays(this),
            pillClickThrough = db.getMeta(GlassPillOverlay.META_CLICK_THROUGH) == "1",
            pillWhenPaused = db.getMeta(GlassPillOverlay.META_WHEN_PAUSED) != "0",
        )
    }

    private fun refreshAllDataViews() {
        refreshTimerPillButton()
        refreshTimerTopics()
        renderTimerSnapshot(latestTimer)
        refreshTodayViews()
        refreshQueueList()
        refreshSyncViews()
        refreshSettingsViews()
    }
}
