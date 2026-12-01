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
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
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

    private var pendingOverlayEnable = false
    private var pendingDeleteSessionId: String? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    private val clearDeleteConfirm = Runnable {
        pendingDeleteSessionId = null
        refreshTodayViews()
    }

    // Header & Bottom Nav
    private lateinit var headerSyncBadge: TextView
    private lateinit var contentHost: FrameLayout
    private val tabContainers = HashMap<Tab, View>()
    private val navButtons = HashMap<Tab, TextView>()

    // Timer Tab
    private lateinit var timerKindBadge: TextView
    private lateinit var timerTargetTitle: TextView
    private lateinit var timerTargetMeta: TextView
    private lateinit var timerBankedPill: TextView
    private lateinit var modeUpBtn: TextView
    private lateinit var modeDownBtn: TextView
    private lateinit var countdownPresetRow: HorizontalScrollView
    private val presetBtns = HashMap<Int, TextView>()
    private lateinit var customPresetBtn: TextView
    private lateinit var timerRing: TimerRingView
    private lateinit var timerClockText: TextView
    private lateinit var timerStateHint: TextView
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
    private lateinit var sessionsContainer: LinearLayout

    // Queue Tab
    private lateinit var queueQuickSetupCard: LinearLayout
    private lateinit var queueQuickHandleInput: EditText
    private lateinit var queueSyncCfBtn: TextView
    private lateinit var queueCountBadge: TextView
    private lateinit var queueSortBtn: TextView
    private val queueFilterBtns = HashMap<QueueFilter, TextView>()
    private lateinit var queueRecycler: RecyclerView
    private lateinit var queueEmptyText: TextView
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
        val brandDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.copper), sizeDp = 11)
        val brandTitle = UiHelpers.makeLabel(this, "Copperlit", sizeSp = 17f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 9)
            }
        }
        headerSyncBadge = UiHelpers.makePill(
            this,
            "Offline",
            Color.argb(38, 125, 139, 158),
            UiHelpers.c(this, R.color.ink_secondary),
            hPadDp = 10,
            vPadDp = 5,
        ).apply {
            setOnClickListener {
                selectTab(Tab.SETTINGS)
                settingsTabView.scrollTo(0, 0)
            }
        }
        header.addView(brandDot)
        header.addView(brandTitle)
        header.addView(headerSyncBadge)

        val topDivider = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 1))
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.border))
        }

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

        val bottomDivider = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 1))
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.border))
        }

        val navH = UiHelpers.dp(this, 6)
        val navV = UiHelpers.dp(this, 8)
        val bottomNav = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.surface))
            setPadding(navH, navV, navH, navV)
        }
        listOf(
            Tab.TIMER to "Timer",
            Tab.TODAY to "Today",
            Tab.QUEUE to "Queue",
            Tab.SETTINGS to "Settings",
        ).forEach { (tab, label) ->
            val btn = TextView(this).apply {
                text = label
                gravity = Gravity.CENTER
                textSize = 12f
                setTypeface(typeface, Typeface.BOLD)
                val p = UiHelpers.dp(this@MainActivity, 9)
                setPadding(0, p, 0, p)
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(this@MainActivity, 2)
                    marginEnd = UiHelpers.dp(this@MainActivity, 2)
                }
                setOnClickListener { selectTab(tab) }
            }
            navButtons[tab] = btn
            bottomNav.addView(btn)
        }

        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            val ime = insets.getInsets(WindowInsetsCompat.Type.ime())
            header.setPadding(headerH + bars.left, headerV + bars.top, headerH + bars.right, headerV)
            contentHost.setPadding(bars.left, 0, bars.right, 0)
            bottomNav.setPadding(navH + bars.left, navV, navH + bars.right, navV + maxOf(bars.bottom, ime.bottom))
            insets
        }

        root.addView(header)
        root.addView(topDivider)
        root.addView(contentHost)
        root.addView(bottomDivider)
        root.addView(bottomNav)
        return root
    }

    private fun selectTab(tab: Tab) {
        activeTab = tab
        tabContainers.forEach { (t, v) -> v.visibility = if (t == tab) View.VISIBLE else View.GONE }
        navButtons.forEach { (t, btn) ->
            val selected = t == tab
            btn.setTextColor(UiHelpers.c(this, if (selected) R.color.ink else R.color.ink_muted))
            btn.background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 10).toFloat()
                setColor(if (selected) UiHelpers.c(this@MainActivity, R.color.surface2) else Color.TRANSPARENT)
            }
        }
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

        val targetCard = UiHelpers.makeCard(this, padDp = 14)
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
        val spacer = View(this).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        targetTop.addView(timerKindBadge)
        targetTop.addView(spacer)
        targetTop.addView(timerBankedPill)

        timerTargetTitle = UiHelpers.makeLabel(this, "Select topic or problem", sizeSp = 17f, bold = true)
        timerTargetMeta = UiHelpers.makeLabel(this, "", sizeSp = 12.5f, colorRes = R.color.ink_secondary)
        targetCard.addView(targetTop)
        targetCard.addView(UiHelpers.space(this, heightDp = 8))
        targetCard.addView(timerTargetTitle)
        targetCard.addView(UiHelpers.space(this, heightDp = 3))
        targetCard.addView(timerTargetMeta)

        // Compact floating Glass Pill + AOD Lock-Screen quick controls under target card
        val overlayBar = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        timerPillBtn = UiHelpers.makeButton(this, "Glass Pill: Off", R.drawable.bg_btn_secondary, compact = true) {
            val active = db.getMeta(GlassPillOverlay.META_ENABLED) == "1" && GlassPillOverlay.canDrawOverlays(this)
            onTogglePill(!active)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        val aodQuickBtn = UiHelpers.makeButton(this, "AOD / Lock Screen", R.drawable.bg_btn_secondary, compact = true) {
            onOpenAmbientMode()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        overlayBar.addView(timerPillBtn)
        overlayBar.addView(aodQuickBtn)

        val timerCard = UiHelpers.makeCard(this, padDp = 16)
        val modeRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            setBackgroundResource(R.drawable.bg_surface2)
            val pad = UiHelpers.dp(this@MainActivity, 4)
            setPadding(pad, pad, pad, pad)
        }
        modeUpBtn = UiHelpers.makeButton(this, "Stopwatch", R.drawable.bg_pill, compact = true) {
            timerService?.setMode("up")
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        modeDownBtn = UiHelpers.makeButton(this, "Countdown", R.drawable.bg_pill, compact = true) {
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
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
            addView(presets, FrameLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT))
        }
        listOf(15, 25, 30, 45, 60).forEach { m ->
            val btn = UiHelpers.makeButton(this, "${m}m", R.drawable.bg_btn_secondary, compact = true) {
                timerService?.setLimitMinutes(m)
            }.apply {
                maxLines = 1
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
            maxLines = 1
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        presets.addView(customPresetBtn)

        val ringSize = UiHelpers.dp(this, 224)
        val ringFrame = FrameLayout(this).apply {
            layoutParams = LinearLayout.LayoutParams(ringSize, ringSize).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                topMargin = UiHelpers.dp(this@MainActivity, 16)
                bottomMargin = UiHelpers.dp(this@MainActivity, 16)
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
        ringCenter.addView(timerStateHint)
        ringCenter.addView(UiHelpers.space(this, heightDp = 2))
        ringCenter.addView(timerClockText)
        ringFrame.addView(timerRing)
        ringFrame.addView(ringCenter)

        val primaryControls = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        timerToggleBtn = UiHelpers.makeButton(this, "Start Focus", R.drawable.bg_btn_primary) {
            handleToggleTimer()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.5f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        takeBreakBtn = UiHelpers.makeButton(this, "Take break", R.drawable.bg_btn_secondary) {
            timerService?.startBreak()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.4f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        timerResetBtn = UiHelpers.makeButton(this, "Reset", R.drawable.bg_btn_secondary) {
            timerService?.reset()
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        primaryControls.addView(timerToggleBtn)
        primaryControls.addView(takeBreakBtn)
        primaryControls.addView(timerResetBtn)
        breakTotalsText = UiHelpers.makeLabel(this, "", sizeSp = 12f, colorRes = R.color.ink_secondary).apply {
            gravity = Gravity.CENTER
            setPadding(0, UiHelpers.dp(this@MainActivity, 8), 0, 0)
        }

        val saveControls = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 8) }
        }
        timerSaveBtn = UiHelpers.makeButton(this, "Save Session", R.drawable.bg_btn_success) {
            saveTimerSession(markSolved = false)
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
        timerSaveSolvedBtn = UiHelpers.makeButton(this, "Save & Solved", R.drawable.bg_btn_primary) {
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
        timerCard.addView(primaryControls)
        timerCard.addView(breakTotalsText)
        timerCard.addView(saveControls)

        val topicsCard = UiHelpers.makeCard(this, padDp = 14)
        val topicsHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val topicsTitle = UiHelpers.makeLabel(this, "Study Topics", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val addTopicBtn = UiHelpers.makeButton(this, "+ New Topic", R.drawable.bg_btn_secondary, compact = true) {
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
        col.addView(overlayBar)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(timerCard)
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
        val accentInt = parseHexColorOrDefault(snap.color, UiHelpers.c(this, R.color.accent))
        if (snap.kind == KIND_PROBLEM) {
            val col = ratingColorInt(snap.problemRating)
            timerKindBadge.text = if (snap.problemRating > 0) "CF ${snap.problemRating}" else "CF PROBLEM"
            timerKindBadge.setTextColor(col)
            (timerKindBadge.background as? GradientDrawable)?.setColor(
                Color.argb(40, Color.red(col), Color.green(col), Color.blue(col)),
            )
            timerSaveSolvedBtn.visibility = View.VISIBLE
        } else {
            timerKindBadge.text = "STUDY TOPIC"
            timerKindBadge.setTextColor(accentInt)
            (timerKindBadge.background as? GradientDrawable)?.setColor(
                Color.argb(40, Color.red(accentInt), Color.green(accentInt), Color.blue(accentInt)),
            )
            timerSaveSolvedBtn.visibility = View.GONE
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
        UiHelpers.styleChip(this, customPresetBtn, !presetBtns.containsKey(snap.limitMin))

        timerClockText.text = snap.visibleClockText
        timerStateHint.text = when {
            snap.onBreak -> "ON BREAK"
            !snap.running && snap.totalMs > 0L -> "PAUSED"
            snap.overtime -> "OVERTIME"
            snap.running && isDown -> "COUNTDOWN · ${snap.limitMin}m"
            snap.running -> "FOCUSING"
            else -> if (isDown) "${snap.limitMin}m COUNTDOWN" else "STOPWATCH"
        }
        timerStateHint.setTextColor(
            UiHelpers.c(this, when {
                snap.onBreak -> R.color.copper
                overtime -> R.color.red
                snap.running -> R.color.accent
                else -> R.color.ink_muted
            }),
        )

        val ringFrac = if (snap.onBreak) {
            0f
        } else if (isDown) {
            snap.progress
        } else if (snap.totalMs > 0L) {
            ((snap.totalMs % 3_600_000L).toFloat() / 3_600_000f).coerceAtLeast(0.03f)
        } else {
            0f
        }
        timerRing.setState(ringFrac, accentInt, overtime)

        timerToggleBtn.text = when {
            snap.onBreak -> "End break"
            snap.running -> "Pause"
            snap.totalMs > 0L -> "Resume"
            else -> "Start Focus"
        }
        timerToggleBtn.setBackgroundResource(
            if (snap.running) R.drawable.bg_btn_danger else R.drawable.bg_btn_primary,
        )
        takeBreakBtn.visibility = if (snap.onBreak) View.GONE else View.VISIBLE
        val count = snap.breaksToday.count
        val breaks = if (count == 1) "1 break" else "$count breaks"
        val breakSummary = "Today · $breaks · ${TimeFmt.formatClock(snap.breaksToday.durationMs)}"
        if (breakTotalsText.text != breakSummary) breakTotalsText.text = breakSummary
        timerResetBtn.alpha = if (snap.totalMs > 0L || snap.running || snap.onBreak) 1f else 0.55f
        timerSaveBtn.alpha = if (snap.totalMs >= 30_000L) 1f else 0.55f

        val targetKey = "${snap.kind}:${snap.key}"
        if (targetKey != lastRenderedTargetKey) {
            lastRenderedTargetKey = targetKey
            refreshTimerTopics()
        }
    }

    private fun styleModeChip(v: TextView, selected: Boolean) {
        v.setTextColor(UiHelpers.c(this, if (selected) R.color.ink else R.color.ink_muted))
        v.background = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(this@MainActivity, 9).toFloat()
            setColor(if (selected) UiHelpers.c(this@MainActivity, R.color.primary) else Color.TRANSPARENT)
        }
    }

    private fun refreshTimerTopics() {
        topicsListContainer.removeAllViews()
        val topics = db.listStudyTopics()
        if (topics.isEmpty()) {
            topicsListContainer.addView(
                UiHelpers.makeLabel(this, "No study topics yet. Tap + New Topic to add one.", colorRes = R.color.ink_muted),
            )
            return
        }
        topics.forEach { t ->
            val selected = latestTimer.kind == KIND_TOPIC && latestTimer.key == t.id
            val row = LinearLayout(this).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                val p = UiHelpers.dp(this@MainActivity, 11)
                setPadding(p, p, p, p)
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 7) }
                background = GradientDrawable().apply {
                    cornerRadius = UiHelpers.dp(this@MainActivity, 10).toFloat()
                    setColor(UiHelpers.c(this@MainActivity, R.color.surface2))
                    setStroke(
                        UiHelpers.dp(this@MainActivity, 1),
                        UiHelpers.c(this@MainActivity, if (selected) R.color.accent else R.color.border),
                    )
                }
                setOnClickListener { selectTimerTarget(KIND_TOPIC, t.id) }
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
            val editBtn = UiHelpers.makeButton(this, "✎", R.drawable.bg_btn_secondary, compact = true) {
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
            row.addView(dot)
            row.addView(textCol)
            row.addView(timePill)
            row.addView(editBtn)
            topicsListContainer.addView(row)
        }
    }

    // -------------------------------------------------------------------------
    // Today Tab
    // -------------------------------------------------------------------------

    private fun buildTodayTab(): View {
        val scroll = ScrollView(this)
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, UiHelpers.dp(this@MainActivity, 24))
        }

        // KPI Row 1: Studied Today & Problems Solved
        val kpiRow1 = LinearLayout(this).apply { orientation = LinearLayout.HORIZONTAL }
        val studiedCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStudiedVal = UiHelpers.makeLabel(this, "0m", sizeSp = 21f, bold = true, tabular = true)
        todayGoalSub = UiHelpers.makeLabel(this, "Goal 2h", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true)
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
        studiedCard.addView(UiHelpers.makeLabel(this, "STUDIED TODAY", sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true))
        studiedCard.addView(UiHelpers.space(this, heightDp = 4))
        studiedCard.addView(todayStudiedVal)
        studiedCard.addView(todayGoalSub)
        studiedCard.addView(todayGoalTrack)

        val solvedCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todaySolvedVal = UiHelpers.makeLabel(this, "0 / 2", sizeSp = 21f, bold = true, tabular = true)
        todaySolvedSub = UiHelpers.makeLabel(this, "0 / 10 this week", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true)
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
        solvedCard.addView(UiHelpers.makeLabel(this, "PROBLEMS SOLVED", sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true))
        solvedCard.addView(UiHelpers.space(this, heightDp = 4))
        solvedCard.addView(todaySolvedVal)
        solvedCard.addView(todaySolvedSub)
        solvedCard.addView(todaySolvedTrack)

        kpiRow1.addView(studiedCard)
        kpiRow1.addView(solvedCard)

        // KPI Row 2: Streaks & Queue health
        val kpiRow2 = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        val studyStreakCard = UiHelpers.makeCard(this, padDp = 12).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStudyStreakVal = UiHelpers.makeLabel(this, "0d", sizeSp = 18f, bold = true, tabular = true)
        todayStudyStreakSub = UiHelpers.makeLabel(this, "Best 0d", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true)
        studyStreakCard.addView(UiHelpers.makeLabel(this, "STUDY STREAK", sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true))
        studyStreakCard.addView(todayStudyStreakVal)
        studyStreakCard.addView(todayStudyStreakSub)

        val solveStreakCard = UiHelpers.makeCard(this, padDp = 12).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todaySolveStreakVal = UiHelpers.makeLabel(this, "0d", sizeSp = 18f, bold = true, tabular = true)
        todaySolveStreakSub = UiHelpers.makeLabel(this, "0 pending", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true)
        solveStreakCard.addView(UiHelpers.makeLabel(this, "SOLVE STREAK", sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true))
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
        val logStudyBtn = UiHelpers.makeButton(this, "+ Log Study", R.drawable.bg_btn_primary, compact = true) {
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

        sevenDayChart = SevenDayChartView(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                UiHelpers.dp(this@MainActivity, 168),
            )
        }
        chartCard.addView(chartHdr)
        chartCard.addView(UiHelpers.space(this, heightDp = 8))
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
        (todayGoalFill.layoutParams as LinearLayout.LayoutParams).weight =
            (stats.studiedTodayMin.toFloat() / goalMin.toFloat()).coerceIn(0f, 1f)
        todayGoalFill.requestLayout()

        todaySolvedVal.text = "${stats.solvedToday} / ${stats.goalDay}"
        todaySolvedSub.text = "${stats.solvedWeek} / ${stats.goalWeek} this week"
        (todaySolvedFill.layoutParams as LinearLayout.LayoutParams).weight =
            (stats.solvedToday.toFloat() / stats.goalDay.coerceAtLeast(1).toFloat()).coerceIn(0f, 1f)
        todaySolvedFill.requestLayout()

        todayStudyStreakVal.text = "${stats.studyStreak}d"
        todayStudyStreakSub.text = "Best ${stats.bestStudyStreak}d · ${TimeFmt.formatDuration(stats.studiedWeekMin)} wk"
        todaySolveStreakVal.text = "${stats.solveStreak}d"
        val dueSummary = stats.dueTodayCount + stats.overdueCount
        todaySolveStreakSub.text = "${stats.pendingCount} pending · $dueSummary due"

        breakdownContainer.removeAllViews()
        if (stats.todayBreakdown.isEmpty()) {
            breakdownContainer.addView(
                UiHelpers.makeLabel(this, "No study sessions logged today.", colorRes = R.color.ink_muted),
            )
        } else {
            val maxMin = stats.todayBreakdown.maxOfOrNull { it.minutes }?.coerceAtLeast(1) ?: 1
            stats.todayBreakdown.forEach { cat ->
                val row = LinearLayout(this).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 9) }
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
                        UiHelpers.dp(this@MainActivity, 5),
                    ).apply { topMargin = UiHelpers.dp(this@MainActivity, 4) }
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

        sevenDayChart.setDays(stats.last7Days)

        sessionsContainer.removeAllViews()
        if (stats.recentSessions.isEmpty()) {
            sessionsContainer.addView(
                UiHelpers.makeLabel(this, "Logged sessions will appear here.", colorRes = R.color.ink_muted),
            )
        } else {
            stats.recentSessions.forEach { s ->
                val row = LinearLayout(this).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    val p = UiHelpers.dp(this@MainActivity, 10)
                    setPadding(p, p, p, p)
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 7) }
                    setBackgroundResource(R.drawable.bg_surface2)
                }
                val dot = UiHelpers.makeDot(this, parseHexColorOrDefault(s.color), sizeDp = 9)
                val info = LinearLayout(this).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginStart = UiHelpers.dp(this@MainActivity, 9)
                        marginEnd = UiHelpers.dp(this@MainActivity, 8)
                    }
                }
                info.addView(UiHelpers.makeLabel(this, s.title, sizeSp = 13.5f, bold = true))
                val sub = "${s.studyDate} · ${s.category}" + if (s.notes.isNotEmpty()) " · ${s.notes}" else ""
                info.addView(UiHelpers.makeLabel(this, sub, sizeSp = 11.5f, colorRes = R.color.ink_muted))

                val dur = UiHelpers.makeLabel(
                    this,
                    TimeFmt.formatDuration(s.minutes),
                    sizeSp = 12.5f,
                    colorRes = R.color.accent,
                    bold = true,
                    tabular = true,
                ).apply {
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 8) }
                }
                val confirming = pendingDeleteSessionId == s.clientId
                val delBtn = UiHelpers.makeButton(
                    this,
                    if (confirming) "Confirm?" else "✕",
                    if (confirming) R.drawable.bg_btn_danger else R.drawable.bg_btn_secondary,
                    compact = true,
                ) {
                    if (pendingDeleteSessionId == s.clientId) {
                        mainHandler.removeCallbacks(clearDeleteConfirm)
                        pendingDeleteSessionId = null
                        db.deleteStudySession(s.clientId)
                        refreshAllDataViews()
                        timerService?.reloadFromDb()
                        syncCoordinator.notifyLocalChange(fast = false)
                    } else {
                        pendingDeleteSessionId = s.clientId
                        mainHandler.removeCallbacks(clearDeleteConfirm)
                        mainHandler.postDelayed(clearDeleteConfirm, 3000L)
                        refreshTodayViews()
                    }
                }
                row.addView(dot)
                row.addView(info)
                row.addView(dur)
                row.addView(delBtn)
                sessionsContainer.addView(row)
            }
        }
    }

    // -------------------------------------------------------------------------
    // Queue Tab
    // -------------------------------------------------------------------------

    private fun buildQueueTab(): View {
        val root = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, UiHelpers.dp(this@MainActivity, 8))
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
        val fetchBtn = UiHelpers.makeButton(this, "Fetch Problems", R.drawable.bg_btn_primary, compact = true) {
            val h = queueQuickHandleInput.text.toString().trim()
            if (h.isEmpty()) {
                UiHelpers.toast(this, "Enter your Codeforces handle")
            } else {
                val cur = db.getSettings()
                db.saveSettings(cur.copy(handle = h))
                syncCoordinator.notifyLocalChange(fast = false)
                onSyncCodeforcesNow()
            }
        }.apply { layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f) }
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

        // Action row: Sync CF, + Add, Replan
        val actionsRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(this@MainActivity, 10) }
        }
        queueSyncCfBtn = UiHelpers.makeButton(this, "↻ Sync CF", R.drawable.bg_btn_primary, compact = true) {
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
        val addProbBtn = UiHelpers.makeButton(this, "+ Add", R.drawable.bg_btn_secondary, compact = true) {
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
        val replanBtn = UiHelpers.makeButton(this, "Replan", R.drawable.bg_btn_secondary, compact = true) {
            onReplanDeadlines(ProblemPlanner.ScheduleMode.ALL)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        actionsRow.addView(queueSyncCfBtn)
        actionsRow.addView(addProbBtn)
        actionsRow.addView(replanBtn)

        val searchInput = UiHelpers.makeInput(this, "Search key, problem, contest...")
        searchInput.addTextChangedListener(object : TextWatcher {
            override fun beforeTextChanged(s: CharSequence?, start: Int, count: Int, after: Int) = Unit
            override fun onTextChanged(s: CharSequence?, start: Int, before: Int, count: Int) = Unit
            override fun afterTextChanged(s: Editable?) {
                queueQuery = s?.toString()?.trim().orEmpty()
                refreshQueueList()
            }
        })

        val filterRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 10)
                bottomMargin = UiHelpers.dp(this@MainActivity, 10)
            }
        }
        listOf(
            QueueFilter.PENDING to "Pending",
            QueueFilter.DUE to "Due",
            QueueFilter.SOLVED to "Solved",
            QueueFilter.ALL to "All",
        ).forEach { (flt, title) ->
            val btn = UiHelpers.makeButton(this, title, R.drawable.bg_btn_secondary, compact = true) {
                queueFilter = flt
                refreshQueueList()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 5) }
            }
            queueFilterBtns[flt] = btn
            filterRow.addView(btn)
        }
        val spacer = View(this).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        queueCountBadge = UiHelpers.makeLabel(this, "0", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(this@MainActivity, 6) }
        }
        queueSortBtn = UiHelpers.makeButton(this, "Sort ▾", R.drawable.bg_btn_secondary, compact = true) {
            showSortPopup()
        }
        filterRow.addView(spacer)
        filterRow.addView(queueCountBadge)
        filterRow.addView(queueSortBtn)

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
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        queueEmptyText = UiHelpers.makeLabel(
            this,
            "No Codeforces problems match this filter.\nTap ↻ Sync CF or + Add, or connect Google Drive in Settings.",
            sizeSp = 13f,
            colorRes = R.color.ink_muted,
        ).apply {
            gravity = Gravity.CENTER
            visibility = View.GONE
            val pad = UiHelpers.dp(this@MainActivity, 24)
            setPadding(pad, pad, pad, pad)
        }

        root.addView(queueQuickSetupCard)
        root.addView(actionsRow)
        root.addView(searchInput)
        root.addView(filterRow)
        root.addView(queueEmptyText)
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
        statuses.forEachIndexed { i, s -> menu.menu.add(0, i, i, s) }
        menu.setOnMenuItemClickListener { item ->
            db.updateProblemStatus(problem.key, statuses[item.itemId])
            refreshQueueList()
            refreshTodayViews()
            syncCoordinator.notifyLocalChange(fast = false)
            true
        }
        menu.show()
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
        opts.forEachIndexed { i, (_, label) -> menu.menu.add(0, i, i, label) }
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
        queueSyncCfBtn.text = if (cfSyncBusy) "Syncing…" else "↻ Sync CF"
        queueFilterBtns.forEach { (flt, btn) -> UiHelpers.styleChip(this, btn, flt == queueFilter) }

        val all = db.listProblems(queueSort)
        val todayStr = LocalDate.now().toString()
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
        problemAdapter.submitList(filtered)
        queueCountBadge.text = "${filtered.size}"
        val isEmpty = filtered.isEmpty()
        queueEmptyText.visibility = if (isEmpty) View.VISIBLE else View.GONE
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
        timerPillBtn.text = if (active) "Glass Pill: On" else "Glass Pill: Off"
        UiHelpers.styleChip(this, timerPillBtn, active)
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
        (headerSyncBadge.background as? GradientDrawable)?.setColor(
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
