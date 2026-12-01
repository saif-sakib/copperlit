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
import android.text.InputType
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import android.widget.Switch
import android.widget.TextView
import androidx.activity.result.contract.ActivityResultContracts
import androidx.appcompat.app.AppCompatActivity
import androidx.core.content.ContextCompat
import androidx.lifecycle.lifecycleScope
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import com.copperlit.app.sync.CloudSyncManager
import com.copperlit.app.sync.GoogleAuth
import com.copperlit.app.sync.LanClient
import com.copperlit.app.sync.SyncMerge
import com.copperlit.app.timer.TimerService
import com.copperlit.app.ui.ProblemAdapter
import com.copperlit.app.ui.SevenDayChartView
import com.copperlit.app.ui.TimerRingView
import com.copperlit.app.ui.UiHelpers
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.nio.charset.StandardCharsets

class MainActivity : AppCompatActivity() {

    private enum class Tab { TIMER, TODAY, QUEUE, SYNC }
    private enum class QueueFilter { PENDING, ALL, SOLVED }

    private lateinit var db: CopperlitDb
    private lateinit var cloudSync: CloudSyncManager
    private lateinit var lanClient: LanClient

    private var timerService: TimerService? = null
    private var serviceBound = false
    private var serviceObserverJob: kotlinx.coroutines.Job? = null
    private var eventsObserverJob: kotlinx.coroutines.Job? = null
    private var latestTimer = TimerSnapshot()
    private var lastRenderedTargetKey = ""

    private var activeTab = Tab.TIMER
    private var queueFilter = QueueFilter.PENDING
    private var queueQuery = ""
    private var lastAutoSyncAtMs = 0L
    private var cloudSyncBusy = false
    private var pendingStartAfterPermission = false
    private var pendingDeleteSessionId: String? = null
    private val mainHandler = Handler(Looper.getMainLooper())
    private val clearDeleteConfirm = Runnable {
        pendingDeleteSessionId = null
        refreshTodayViews()
    }

    // Top bar & tab chrome
    private lateinit var headerSyncBadge: TextView
    private lateinit var contentHost: FrameLayout
    private val tabContainers = HashMap<Tab, View>()
    private val navButtons = HashMap<Tab, TextView>()

    // Timer tab views
    private lateinit var timerKindBadge: TextView
    private lateinit var timerTargetTitle: TextView
    private lateinit var timerTargetMeta: TextView
    private lateinit var timerBankedPill: TextView
    private lateinit var modeUpBtn: TextView
    private lateinit var modeDownBtn: TextView
    private lateinit var countdownPresetRow: LinearLayout
    private val presetBtns = HashMap<Int, TextView>()
    private lateinit var customPresetBtn: TextView
    private lateinit var timerRing: TimerRingView
    private lateinit var timerClockText: TextView
    private lateinit var timerStateHint: TextView
    private lateinit var timerToggleBtn: TextView
    private lateinit var timerResetBtn: TextView
    private lateinit var timerSaveBtn: TextView
    private lateinit var timerSaveSolvedBtn: TextView
    private lateinit var topicsListContainer: LinearLayout

    // Today tab views
    private lateinit var todayStudiedVal: TextView
    private lateinit var todayGoalSub: TextView
    private lateinit var todayGoalFill: View
    private lateinit var todayGoalTrack: LinearLayout
    private lateinit var todayStreakVal: TextView
    private lateinit var todayStreakSub: TextView
    private lateinit var breakdownContainer: LinearLayout
    private lateinit var sevenDayChart: SevenDayChartView
    private lateinit var sessionsContainer: LinearLayout

    // Queue tab views
    private lateinit var queueCountBadge: TextView
    private val queueFilterBtns = HashMap<QueueFilter, TextView>()
    private lateinit var queueRecycler: RecyclerView
    private lateinit var queueEmptyText: TextView
    private lateinit var problemAdapter: ProblemAdapter

    // Sync tab views
    private lateinit var driveStatusBadge: TextView
    private lateinit var driveAccountText: TextView
    private lateinit var driveSummaryText: TextView
    private lateinit var driveSyncNowBtn: TextView
    private lateinit var driveConnectBtn: TextView
    private lateinit var driveDisconnectBtn: TextView
    private lateinit var driveOauthToggleBtn: TextView
    private lateinit var driveOauthFieldsBox: LinearLayout
    private lateinit var clientIdInput: android.widget.EditText
    private lateinit var clientSecretInput: android.widget.EditText
    private var showOauthFields = false
    private lateinit var lanUrlInput: android.widget.EditText
    private lateinit var lanTokenInput: android.widget.EditText
    private lateinit var lanStatusText: TextView
    private lateinit var goalMinutesText: TextView
    private lateinit var soundSwitch: Switch

    private val notifPermissionLauncher = registerForActivityResult(
        ActivityResultContracts.RequestPermission(),
    ) { _ ->
        if (pendingStartAfterPermission) {
            pendingStartAfterPermission = false
            timerService?.toggle()
        }
    }

    private val exportJsonLauncher = registerForActivityResult(
        ActivityResultContracts.CreateDocument("application/json"),
    ) { uri ->
        if (uri == null) return@registerForActivityResult
        lifecycleScope.launch {
            val res = runCatching {
                val json = withContext(Dispatchers.IO) {
                    val snap = db.buildLocalSnapshot()
                    SyncJson.encodeSnapshot(snap)
                }
                withContext(Dispatchers.IO) {
                    contentResolver.openOutputStream(uri)?.use { out ->
                        out.write(json.toByteArray(StandardCharsets.UTF_8))
                    } ?: error("Unable to open output file")
                }
            }
            if (res.isSuccess) {
                UiHelpers.toast(this@MainActivity, "Exported Copperlit backup JSON")
            } else {
                UiHelpers.toast(this@MainActivity, "Export failed: ${res.exceptionOrNull()?.message}")
            }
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
                    val local = db.buildLocalSnapshot()
                    val (merged, stats) = SyncMerge.mergeSnapshots(local, remote, cloudSync.syncedNowMs())
                    db.applyMergedSnapshot(merged)
                    stats
                }
            }
            if (res.isSuccess) {
                val stats = res.getOrThrow()
                timerService?.reloadFromDb()
                refreshAllDataViews()
                UiHelpers.toast(
                    this@MainActivity,
                    "Imported +${stats.pulledProblems} problems, +${stats.pulledSessions} sessions",
                )
            } else {
                UiHelpers.toast(this@MainActivity, "Import failed: ${res.exceptionOrNull()?.message}")
            }
        }
    }

    private val serviceConn = object : ServiceConnection {
        override fun onServiceConnected(name: ComponentName?, service: IBinder?) {
            val svc = (service as? TimerService.LocalBinder)?.getService() ?: return
            timerService = svc
            serviceBound = true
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
                    if (ev.startsWith("saved:")) {
                        refreshTodayViews()
                        refreshTimerTopics()
                        refreshQueueList()
                        triggerDriveAutoSync(force = true)
                    } else if (ev == "overtime") {
                        UiHelpers.toast(this@MainActivity, "Countdown finished — counting overtime")
                    }
                }
            }
        }

        override fun onServiceDisconnected(name: ComponentName?) {
            serviceBound = false
            timerService = null
        }
    }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        db = CopperlitDb(applicationContext)
        cloudSync = CloudSyncManager(applicationContext, db)
        lanClient = LanClient(db)

        showOauthFields = !GoogleAuth.hasBuiltinCredentials() && !cloudSync.getStatus().isConnected

        setContentView(buildRootView())
        selectTab(Tab.TIMER)
        refreshAllDataViews()
    }

    override fun onStart() {
        super.onStart()
        val intent = Intent(this, TimerService::class.java)
        bindService(intent, serviceConn, Context.BIND_AUTO_CREATE)
        refreshAllDataViews()
        triggerDriveAutoSync(force = false)
    }

    override fun onStop() {
        super.onStop()
        serviceObserverJob?.cancel()
        eventsObserverJob?.cancel()
        if (serviceBound) {
            unbindService(serviceConn)
            serviceBound = false
        }
    }

    override fun onDestroy() {
        mainHandler.removeCallbacks(clearDeleteConfirm)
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

        // Top header bar
        val header = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.surface))
            val h = UiHelpers.dp(this@MainActivity, 14)
            val v = UiHelpers.dp(this@MainActivity, 10)
            setPadding(h, v, h, v)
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
                if (cloudSync.getStatus().isConnected) {
                    runDriveSync(pollOnly = false)
                } else {
                    selectTab(Tab.SYNC)
                }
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
        tabContainers[Tab.TIMER] = buildTimerTab()
        tabContainers[Tab.TODAY] = buildTodayTab()
        tabContainers[Tab.QUEUE] = buildQueueTab()
        tabContainers[Tab.SYNC] = buildSyncTab()
        tabContainers.values.forEach {
            it.visibility = View.GONE
            contentHost.addView(it)
        }

        val bottomDivider = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(this@MainActivity, 1))
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.border))
        }

        val bottomNav = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            setBackgroundColor(UiHelpers.c(this@MainActivity, R.color.surface))
            val vPad = UiHelpers.dp(this@MainActivity, 8)
            setPadding(UiHelpers.dp(this@MainActivity, 6), vPad, UiHelpers.dp(this@MainActivity, 6), vPad)
        }
        listOf(
            Tab.TIMER to "Timer",
            Tab.TODAY to "Today",
            Tab.QUEUE to "Queue",
            Tab.SYNC to "Sync",
        ).forEach { (tab, label) ->
            val btn = TextView(this).apply {
                text = label
                gravity = Gravity.CENTER
                textSize = 13f
                setTypeface(typeface, Typeface.BOLD)
                val p = UiHelpers.dp(this@MainActivity, 10)
                setPadding(0, p, 0, p)
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(this@MainActivity, 3)
                    marginEnd = UiHelpers.dp(this@MainActivity, 3)
                }
                setOnClickListener { selectTab(tab) }
            }
            navButtons[tab] = btn
            bottomNav.addView(btn)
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
            btn.setTextColor(
                UiHelpers.c(this, if (selected) R.color.ink else R.color.ink_muted),
            )
            btn.background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(this@MainActivity, 10).toFloat()
                setColor(
                    if (selected) UiHelpers.c(this@MainActivity, R.color.surface2)
                    else Color.TRANSPARENT,
                )
            }
        }
        if (tab == Tab.TODAY) refreshTodayViews()
        if (tab == Tab.QUEUE) refreshQueueList()
        if (tab == Tab.SYNC) refreshSyncViews()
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

        // Target summary card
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
            "Banked 0m",
            UiHelpers.c(this, R.color.surface2),
            UiHelpers.c(this, R.color.ink_secondary),
        ).apply {
            fontFeatureSettings = "tnum"
        }
        val spacer = View(this).apply {
            layoutParams = LinearLayout.LayoutParams(0, 1, 1f)
        }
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

        // Focus Timer Card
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
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        modeDownBtn = UiHelpers.makeButton(this, "Countdown", R.drawable.bg_pill, compact = true) {
            timerService?.setMode("down")
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        modeRow.addView(modeUpBtn)
        modeRow.addView(modeDownBtn)

        countdownPresetRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 10)
            }
        }
        listOf(15, 25, 30, 45, 60).forEach { m ->
            val btn = UiHelpers.makeButton(this, "${m}m", R.drawable.bg_btn_secondary, compact = true) {
                timerService?.setLimitMinutes(m)
            }.apply {
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginEnd = UiHelpers.dp(this@MainActivity, 5)
                }
            }
            presetBtns[m] = btn
            countdownPresetRow.addView(btn)
        }
        customPresetBtn = UiHelpers.makeButton(this, "Custom", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.showCustomMinutesDialog(this, latestTimer.limitMin) { mins ->
                timerService?.setLimitMinutes(mins)
            }
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.25f)
        }
        countdownPresetRow.addView(customPresetBtn)

        // Ring + Clock Overlay
        val ringSize = UiHelpers.dp(this, 224)
        val ringFrame = FrameLayout(this).apply {
            layoutParams = LinearLayout.LayoutParams(ringSize, ringSize).apply {
                gravity = Gravity.CENTER_HORIZONTAL
                topMargin = UiHelpers.dp(this@MainActivity, 16)
                bottomMargin = UiHelpers.dp(this@MainActivity, 16)
            }
        }
        timerRing = TimerRingView(this).apply {
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
        }
        val ringCenter = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER
            layoutParams = FrameLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.MATCH_PARENT,
            )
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

        // Control rows
        val primaryControls = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        timerToggleBtn = UiHelpers.makeButton(this, "Start Focus", R.drawable.bg_btn_primary) {
            handleToggleTimer()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.5f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        timerResetBtn = UiHelpers.makeButton(this, "Reset", R.drawable.bg_btn_secondary) {
            timerService?.reset()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        primaryControls.addView(timerToggleBtn)
        primaryControls.addView(timerResetBtn)

        val saveControls = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        timerSaveBtn = UiHelpers.makeButton(this, "Save Session", R.drawable.bg_btn_success) {
            saveTimerSession(markSolved = false)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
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
        timerCard.addView(saveControls)

        // Study Topics card
        val topicsCard = UiHelpers.makeCard(this, padDp = 14)
        val topicsHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val topicsTitle = UiHelpers.makeLabel(this, "Study Topics", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val addTopicBtn = UiHelpers.makeButton(this, "+ New Topic", R.drawable.bg_btn_secondary, compact = true) {
            UiHelpers.showNewTopicDialog(this) { name, cat, colHex ->
                val created = db.createTopic(name, cat, colHex)
                selectTimerTarget(KIND_TOPIC, created.id)
                refreshTimerTopics()
                triggerDriveAutoSync(force = true)
            }
        }
        topicsHdr.addView(topicsTitle)
        topicsHdr.addView(addTopicBtn)
        topicsListContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
        }
        topicsCard.addView(topicsHdr)
        topicsCard.addView(UiHelpers.space(this, heightDp = 10))
        topicsCard.addView(topicsListContainer)

        col.addView(targetCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(timerCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(topicsCard)
        scroll.addView(col)
        return scroll
    }

    private fun handleToggleTimer() {
        val svc = timerService ?: return
        if (!latestTimer.running && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            val granted = ContextCompat.checkSelfPermission(
                this,
                Manifest.permission.POST_NOTIFICATIONS,
            ) == PackageManager.PERMISSION_GRANTED
            if (!granted) {
                pendingStartAfterPermission = true
                notifPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
                return
            }
        }
        svc.toggle()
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
        styleModeChip(modeUpBtn, !isDown)
        styleModeChip(modeDownBtn, isDown)
        countdownPresetRow.visibility = if (isDown) View.VISIBLE else View.GONE
        presetBtns.forEach { (mins, btn) -> stylePresetChip(btn, snap.limitMin == mins) }
        stylePresetChip(customPresetBtn, !presetBtns.containsKey(snap.limitMin))

        timerClockText.text = snap.clockText
        timerStateHint.text = when {
            snap.overtime -> "OVERTIME"
            snap.running && isDown -> "COUNTDOWN · ${snap.limitMin}m"
            snap.running -> "FOCUSING"
            snap.totalMs > 0L -> "PAUSED"
            else -> if (isDown) "${snap.limitMin}m COUNTDOWN" else "STOPWATCH"
        }
        timerStateHint.setTextColor(
            UiHelpers.c(this, if (snap.overtime) R.color.red else if (snap.running) R.color.accent else R.color.ink_muted),
        )

        val ringFrac = if (isDown) {
            snap.progress
        } else if (snap.totalMs > 0L) {
            ((snap.totalMs % 3_600_000L).toFloat() / 3_600_000f).coerceAtLeast(0.03f)
        } else {
            0f
        }
        timerRing.setState(ringFrac, accentInt, snap.overtime)

        timerToggleBtn.text = when {
            snap.running -> "Pause"
            snap.totalMs > 0L -> "Resume"
            else -> "Start Focus"
        }
        timerToggleBtn.setBackgroundResource(
            if (snap.running) R.drawable.bg_btn_danger else R.drawable.bg_btn_primary,
        )
        timerResetBtn.alpha = if (snap.totalMs > 0L || snap.running) 1f else 0.55f
        val canSaveTime = snap.totalMs >= 30_000L
        timerSaveBtn.alpha = if (canSaveTime) 1f else 0.55f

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

    private fun stylePresetChip(v: TextView, selected: Boolean) {
        v.setTextColor(UiHelpers.c(this, if (selected) R.color.ink else R.color.ink_secondary))
        v.background = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(this@MainActivity, 8).toFloat()
            setColor(
                if (selected) UiHelpers.c(this@MainActivity, R.color.primary)
                else UiHelpers.c(this@MainActivity, R.color.surface2),
            )
            setStroke(
                UiHelpers.dp(this@MainActivity, 1),
                UiHelpers.c(this@MainActivity, if (selected) R.color.accent else R.color.border),
            )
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
                ).apply {
                    bottomMargin = UiHelpers.dp(this@MainActivity, 7)
                }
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
            )
            row.addView(dot)
            row.addView(textCol)
            row.addView(timePill)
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

        // KPI row
        val kpiRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        val studiedCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStudiedVal = UiHelpers.makeLabel(this, "0m", sizeSp = 22f, bold = true, tabular = true)
        todayGoalSub = UiHelpers.makeLabel(this, "Goal 2h", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true)
        todayGoalTrack = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                UiHelpers.dp(this@MainActivity, 6),
            ).apply {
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
        studiedCard.addView(UiHelpers.makeLabel(this, "STUDIED TODAY", sizeSp = 11f, colorRes = R.color.ink_muted, bold = true))
        studiedCard.addView(UiHelpers.space(this, heightDp = 4))
        studiedCard.addView(todayStudiedVal)
        studiedCard.addView(todayGoalSub)
        studiedCard.addView(todayGoalTrack)

        val streakCard = UiHelpers.makeCard(this, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(this@MainActivity, 6)
            }
        }
        todayStreakVal = UiHelpers.makeLabel(this, "0d", sizeSp = 22f, bold = true, tabular = true)
        todayStreakSub = UiHelpers.makeLabel(this, "Best 0d · 0 solved", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true)
        streakCard.addView(UiHelpers.makeLabel(this, "STUDY STREAK", sizeSp = 11f, colorRes = R.color.ink_muted, bold = true))
        streakCard.addView(UiHelpers.space(this, heightDp = 4))
        streakCard.addView(todayStreakVal)
        streakCard.addView(todayStreakSub)

        kpiRow.addView(studiedCard)
        kpiRow.addView(streakCard)

        // Today Breakdown Card
        val breakdownCard = UiHelpers.makeCard(this, padDp = 14)
        val bHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val bTitle = UiHelpers.makeLabel(this, "Today's Breakdown", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val logStudyBtn = UiHelpers.makeButton(this, "+ Log Study", R.drawable.bg_btn_primary, compact = true) {
            UiHelpers.showLogStudyDialog(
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
                triggerDriveAutoSync(force = true)
                UiHelpers.toast(this, "Logged ${TimeFmt.formatDuration(mins)}")
            }
        }
        bHdr.addView(bTitle)
        bHdr.addView(logStudyBtn)
        breakdownContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
        }
        breakdownCard.addView(bHdr)
        breakdownCard.addView(UiHelpers.space(this, heightDp = 10))
        breakdownCard.addView(breakdownContainer)

        // 7-day stacked chart Card
        val chartCard = UiHelpers.makeCard(this, padDp = 14)
        val chartHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val chartTitle = UiHelpers.makeLabel(this, "Last 7 Days", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val legendCfDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.copper), sizeDp = 8)
        val legendCfTxt = UiHelpers.makeLabel(this, " CF  ", sizeSp = 11f, colorRes = R.color.ink_secondary)
        val legendStudyDot = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.accent), sizeDp = 8)
        val legendStudyTxt = UiHelpers.makeLabel(this, " Study", sizeSp = 11f, colorRes = R.color.ink_secondary)
        chartHdr.addView(chartTitle)
        chartHdr.addView(legendCfDot)
        chartHdr.addView(legendCfTxt)
        chartHdr.addView(legendStudyDot)
        chartHdr.addView(legendStudyTxt)

        sevenDayChart = SevenDayChartView(this).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                UiHelpers.dp(this@MainActivity, 168),
            )
        }
        chartCard.addView(chartHdr)
        chartCard.addView(UiHelpers.space(this, heightDp = 8))
        chartCard.addView(sevenDayChart)

        // Recent sessions Card
        val sessionsCard = UiHelpers.makeCard(this, padDp = 14)
        sessionsCard.addView(UiHelpers.makeLabel(this, "Recent Sessions", sizeSp = 15f, bold = true))
        sessionsCard.addView(UiHelpers.space(this, heightDp = 10))
        sessionsContainer = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
        }
        sessionsCard.addView(sessionsContainer)

        col.addView(kpiRow)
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
        val goal = stats.goalStudyMin.coerceAtLeast(15)
        val pct = ((stats.studiedTodayMin.toFloat() / goal.toFloat()) * 100f).toInt().coerceIn(0, 999)
        todayGoalSub.text = "Goal ${TimeFmt.formatDuration(goal)} ($pct%)"
        val fillFrac = (stats.studiedTodayMin.toFloat() / goal.toFloat()).coerceIn(0f, 1f)
        (todayGoalFill.layoutParams as LinearLayout.LayoutParams).weight = fillFrac
        todayGoalTrack.weightSum = 1f
        todayGoalFill.requestLayout()

        todayStreakVal.text = "${stats.studyStreak}d"
        todayStreakSub.text = "Best ${stats.bestStudyStreak}d · ${stats.solvedToday} solved"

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
                    ).apply {
                        bottomMargin = UiHelpers.dp(this@MainActivity, 9)
                    }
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
                    ).apply {
                        topMargin = UiHelpers.dp(this@MainActivity, 4)
                    }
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
                    ).apply {
                        bottomMargin = UiHelpers.dp(this@MainActivity, 7)
                    }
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
                    ).apply {
                        marginEnd = UiHelpers.dp(this@MainActivity, 8)
                    }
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
                        triggerDriveAutoSync(force = true)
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

        val searchInput = UiHelpers.makeInput(this, "Search problem, index, contest...")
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
            QueueFilter.ALL to "All",
            QueueFilter.SOLVED to "Solved",
        ).forEach { (flt, title) ->
            val btn = UiHelpers.makeButton(this, title, R.drawable.bg_btn_secondary, compact = true) {
                queueFilter = flt
                refreshQueueList()
            }.apply {
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply {
                    marginEnd = UiHelpers.dp(this@MainActivity, 7)
                }
            }
            queueFilterBtns[flt] = btn
            filterRow.addView(btn)
        }
        val spacer = View(this).apply { layoutParams = LinearLayout.LayoutParams(0, 1, 1f) }
        queueCountBadge = UiHelpers.makeLabel(this, "0", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true)
        filterRow.addView(spacer)
        filterRow.addView(queueCountBadge)

        problemAdapter = ProblemAdapter(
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
            "No Codeforces problems in this view yet.\nConnect Google Drive or LAN Remote in the Sync tab to pull your Desktop queue.",
            sizeSp = 13f,
            colorRes = R.color.ink_muted,
        ).apply {
            gravity = Gravity.CENTER
            visibility = View.GONE
            val pad = UiHelpers.dp(this@MainActivity, 24)
            setPadding(pad, pad, pad, pad)
        }

        root.addView(searchInput)
        root.addView(filterRow)
        root.addView(queueEmptyText)
        root.addView(queueRecycler)
        return root
    }

    private fun showStatusPopup(problem: Problem, anchor: View) {
        val menu = PopupMenu(this, anchor)
        val statuses = listOf(STATUS_TODO, STATUS_DOING, STATUS_SOLVED, STATUS_SKIPPED)
        statuses.forEachIndexed { i, s -> menu.menu.add(0, i, i, s) }
        menu.setOnMenuItemClickListener { item ->
            val chosen = statuses[item.itemId]
            db.updateProblemStatus(problem.key, chosen)
            refreshQueueList()
            refreshTodayViews()
            triggerDriveAutoSync(force = true)
            true
        }
        menu.show()
    }

    private fun refreshQueueList() {
        queueFilterBtns.forEach { (flt, btn) -> stylePresetChip(btn, flt == queueFilter) }
        val all = db.listProblems()
        val q = queueQuery.lowercase()
        val filtered = all.filter { p ->
            val matchesTab = when (queueFilter) {
                QueueFilter.PENDING -> p.status == STATUS_TODO || p.status == STATUS_DOING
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
        queueCountBadge.text = "${filtered.size} shown"
        val isEmpty = filtered.isEmpty()
        queueEmptyText.visibility = if (isEmpty) View.VISIBLE else View.GONE
        queueRecycler.visibility = if (isEmpty) View.GONE else View.VISIBLE
    }

    // -------------------------------------------------------------------------
    // Sync Tab
    // -------------------------------------------------------------------------

    private fun buildSyncTab(): View {
        val scroll = ScrollView(this)
        val col = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(this@MainActivity, 14)
            setPadding(p, p, p, UiHelpers.dp(this@MainActivity, 24))
        }

        // Card 1: Google Drive Cloud Sync (Recommended)
        val driveCard = UiHelpers.makeCard(this, padDp = 15)
        val dHdr = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val dTitle = UiHelpers.makeLabel(this, "Google Drive Sync", sizeSp = 16f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveStatusBadge = UiHelpers.makePill(
            this,
            "Disconnected",
            Color.argb(40, 125, 139, 158),
            UiHelpers.c(this, R.color.ink_secondary),
        )
        dHdr.addView(dTitle)
        dHdr.addView(driveStatusBadge)

        driveAccountText = UiHelpers.makeLabel(
            this,
            "Syncs directly to your own private Google Drive App Data folder (zero backend).",
            sizeSp = 12.5f,
            colorRes = R.color.ink_secondary,
        )
        driveSummaryText = UiHelpers.makeLabel(this, "", sizeSp = 12f, colorRes = R.color.ink_muted)

        val dBtnRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        driveConnectBtn = UiHelpers.makeButton(this, "Sign in with Google Drive", R.drawable.bg_btn_primary) {
            connectGoogleDrive()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        driveSyncNowBtn = UiHelpers.makeButton(this, "Sync Now", R.drawable.bg_btn_primary) {
            runDriveSync(pollOnly = false)
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        driveDisconnectBtn = UiHelpers.makeButton(this, "Disconnect", R.drawable.bg_btn_secondary) {
            cloudSync.disconnectGoogleDrive()
            refreshSyncViews()
            UiHelpers.toast(this, "Disconnected Google Drive")
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f)
        }
        dBtnRow.addView(driveConnectBtn)
        dBtnRow.addView(driveSyncNowBtn)
        dBtnRow.addView(driveDisconnectBtn)

        driveOauthToggleBtn = UiHelpers.makeButton(this, "OAuth Client Settings", R.drawable.bg_btn_secondary, compact = true) {
            showOauthFields = !showOauthFields
            driveOauthFieldsBox.visibility = if (showOauthFields) View.VISIBLE else View.GONE
        }

        driveOauthFieldsBox = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
            visibility = View.GONE
        }
        val authStatus = cloudSync.getStatus()
        clientIdInput = UiHelpers.makeInput(this, "Google OAuth Client ID (Desktop app)", authStatus.clientId)
        clientSecretInput = UiHelpers.makeInput(
            this,
            "Client Secret (optional for Desktop PKCE)",
            "",
            InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD,
        )
        val oauthHint = UiHelpers.makeLabel(
            this,
            "Use the same Google Cloud 'Desktop app' Client ID on Desktop & Android so both share one private copperlit-sync.json file.",
            sizeSp = 11.5f,
            colorRes = R.color.ink_muted,
        )
        val openConsoleBtn = UiHelpers.makeButton(
            this,
            "Open Google Cloud Credentials ↗",
            R.drawable.bg_btn_secondary,
            compact = true,
        ) {
            UiHelpers.openExternalUrl(this, "https://console.cloud.google.com/apis/credentials")
        }
        driveOauthFieldsBox.addView(UiHelpers.space(this, heightDp = 10))
        driveOauthFieldsBox.addView(clientIdInput)
        driveOauthFieldsBox.addView(UiHelpers.space(this, heightDp = 8))
        driveOauthFieldsBox.addView(clientSecretInput)
        driveOauthFieldsBox.addView(UiHelpers.space(this, heightDp = 6))
        driveOauthFieldsBox.addView(oauthHint)
        driveOauthFieldsBox.addView(UiHelpers.space(this, heightDp = 8))
        driveOauthFieldsBox.addView(openConsoleBtn)

        driveCard.addView(dHdr)
        driveCard.addView(UiHelpers.space(this, heightDp = 6))
        driveCard.addView(driveAccountText)
        driveCard.addView(UiHelpers.space(this, heightDp = 4))
        driveCard.addView(driveSummaryText)
        driveCard.addView(UiHelpers.space(this, heightDp = 12))
        driveCard.addView(dBtnRow)
        driveCard.addView(UiHelpers.space(this, heightDp = 8))
        driveCard.addView(driveOauthToggleBtn)
        driveCard.addView(driveOauthFieldsBox)

        // Card 2: LAN Live PC Remote
        val lanCard = UiHelpers.makeCard(this, padDp = 15)
        lanCard.addView(UiHelpers.makeLabel(this, "LAN Live PC Remote", sizeSp = 16f, bold = true))
        lanCard.addView(UiHelpers.space(this, heightDp = 4))
        lanCard.addView(
            UiHelpers.makeLabel(
                this,
                "Optional instant sync over Wi-Fi or Tailscale with Desktop Phone Remote.",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        lanUrlInput = UiHelpers.makeInput(this, "PC URL (e.g. http://192.168.1.25:18421)", lanClient.getUrl())
        lanTokenInput = UiHelpers.makeInput(this, "12-char Pairing Token", lanClient.getToken())
        lanStatusText = UiHelpers.makeLabel(this, "", sizeSp = 12f, colorRes = R.color.ink_muted)

        val lanBtnRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        val lanSyncBtn = UiHelpers.makeButton(this, "Sync with PC", R.drawable.bg_btn_primary) {
            lanClient.saveConfig(lanUrlInput.text.toString(), lanTokenInput.text.toString())
            syncWithLan()
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.3f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        val lanClearBtn = UiHelpers.makeButton(this, "Clear", R.drawable.bg_btn_secondary) {
            lanClient.clearConfig()
            lanUrlInput.setText("")
            lanTokenInput.setText("")
            lanStatusText.text = "Cleared LAN settings"
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.8f)
        }
        lanBtnRow.addView(lanSyncBtn)
        lanBtnRow.addView(lanClearBtn)

        lanCard.addView(UiHelpers.space(this, heightDp = 10))
        lanCard.addView(lanUrlInput)
        lanCard.addView(UiHelpers.space(this, heightDp = 8))
        lanCard.addView(lanTokenInput)
        lanCard.addView(UiHelpers.space(this, heightDp = 10))
        lanCard.addView(lanBtnRow)
        lanCard.addView(UiHelpers.space(this, heightDp = 6))
        lanCard.addView(lanStatusText)

        // Card 3: Preferences & Backup
        val prefsCard = UiHelpers.makeCard(this, padDp = 15)
        prefsCard.addView(UiHelpers.makeLabel(this, "Goal, Sound & Backup", sizeSp = 16f, bold = true))
        prefsCard.addView(UiHelpers.space(this, heightDp = 10))

        val goalRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val goalLabel = UiHelpers.makeLabel(this, "Daily Study Goal", sizeSp = 13.5f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val goalMinus = UiHelpers.makeButton(this, "-15m", R.drawable.bg_btn_secondary, compact = true) {
            adjustDailyGoal(-15)
        }
        goalMinutesText = UiHelpers.makeLabel(this, "2h", sizeSp = 13.5f, bold = true, tabular = true).apply {
            gravity = Gravity.CENTER
            val p = UiHelpers.dp(this@MainActivity, 12)
            setPadding(p, 0, p, 0)
        }
        val goalPlus = UiHelpers.makeButton(this, "+15m", R.drawable.bg_btn_secondary, compact = true) {
            adjustDailyGoal(15)
        }
        goalRow.addView(goalLabel)
        goalRow.addView(goalMinus)
        goalRow.addView(goalMinutesText)
        goalRow.addView(goalPlus)

        val soundRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(this@MainActivity, 12)
                bottomMargin = UiHelpers.dp(this@MainActivity, 12)
            }
        }
        val soundLbl = UiHelpers.makeLabel(this, "Countdown Alarm Sound", sizeSp = 13.5f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        soundSwitch = Switch(this).apply {
            isChecked = db.getMeta("sound_enabled") != "0"
            setOnCheckedChangeListener { _, isChecked ->
                db.setMeta("sound_enabled", if (isChecked) "1" else "0")
            }
        }
        soundRow.addView(soundLbl)
        soundRow.addView(soundSwitch)

        val backupRow = LinearLayout(this).apply {
            orientation = LinearLayout.HORIZONTAL
        }
        val exportBtn = UiHelpers.makeButton(this, "Export JSON", R.drawable.bg_btn_secondary) {
            exportJsonLauncher.launch("copperlit-backup-${TimeFmt.todayLocalIso()}.json")
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(this@MainActivity, 8)
            }
        }
        val importBtn = UiHelpers.makeButton(this, "Import JSON", R.drawable.bg_btn_secondary) {
            importJsonLauncher.launch(arrayOf("application/json", "*/*"))
        }.apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        backupRow.addView(exportBtn)
        backupRow.addView(importBtn)

        prefsCard.addView(goalRow)
        prefsCard.addView(soundRow)
        prefsCard.addView(backupRow)

        col.addView(driveCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(lanCard)
        col.addView(UiHelpers.space(this, heightDp = 12))
        col.addView(prefsCard)
        scroll.addView(col)
        return scroll
    }

    private fun adjustDailyGoal(deltaMin: Int) {
        val cur = db.getSettings()
        val next = (cur.goalStudyMin + deltaMin).coerceIn(15, 720)
        db.saveSettings(cur.copy(goalStudyMin = next))
        refreshSyncViews()
        refreshTodayViews()
        triggerDriveAutoSync(force = true)
    }

    private fun connectGoogleDrive() {
        val cid = clientIdInput.text.toString().trim()
        val csec = clientSecretInput.text.toString().trim()
        driveConnectBtn.isEnabled = false
        driveSummaryText.text = "Opening Google sign-in..."
        lifecycleScope.launch {
            val res = runCatching {
                cloudSync.connectGoogleDrive(this@MainActivity, cid, csec)
            }
            driveConnectBtn.isEnabled = true
            if (res.isSuccess) {
                showOauthFields = false
                timerService?.reloadFromDb()
                refreshAllDataViews()
                UiHelpers.toast(this@MainActivity, "Google Drive connected")
            } else {
                val msg = res.exceptionOrNull()?.message ?: "Google sign-in failed"
                driveSummaryText.text = msg
                UiHelpers.toast(this@MainActivity, msg)
            }
        }
    }

    private fun triggerDriveAutoSync(force: Boolean) {
        if (!cloudSync.getStatus().isConnected) return
        val now = System.currentTimeMillis()
        if (!force && now - lastAutoSyncAtMs < 20_000L) return
        runDriveSync(pollOnly = !force, quiet = true)
    }

    private fun runDriveSync(pollOnly: Boolean, quiet: Boolean = false) {
        if (cloudSyncBusy) return
        cloudSyncBusy = true
        refreshSyncBadge("Syncing...", R.color.accent)
        lifecycleScope.launch {
            val res = runCatching { cloudSync.syncGoogleDrive(pollOnly = pollOnly) }
            cloudSyncBusy = false
            lastAutoSyncAtMs = System.currentTimeMillis()
            if (res.isSuccess) {
                val out = res.getOrThrow()
                if (!out.notModified && (out.pulledProblems > 0 || out.pulledTopics > 0 || out.pulledSessions > 0 || out.timerUpdated || out.deletedItems > 0)) {
                    timerService?.reloadFromDb()
                    refreshAllDataViews()
                } else {
                    refreshSyncViews()
                }
                if (!quiet) {
                    UiHelpers.toast(this@MainActivity, out.summary)
                }
            } else {
                refreshSyncViews()
                if (!quiet) {
                    UiHelpers.toast(this@MainActivity, res.exceptionOrNull()?.message ?: "Sync failed")
                }
            }
        }
    }

    private fun syncWithLan() {
        lanStatusText.text = "Syncing with PC..."
        lifecycleScope.launch {
            val res = runCatching { lanClient.syncWithPc() }
            if (res.isSuccess) {
                val msg = res.getOrThrow()
                lanStatusText.text = msg
                timerService?.reloadFromDb()
                refreshAllDataViews()
                UiHelpers.toast(this@MainActivity, msg)
            } else {
                val err = res.exceptionOrNull()?.message ?: "LAN sync failed"
                lanStatusText.text = err
                UiHelpers.toast(this@MainActivity, err)
            }
        }
    }

    private fun refreshSyncBadge(label: String, colorRes: Int) {
        val fg = UiHelpers.c(this, colorRes)
        headerSyncBadge.text = label
        headerSyncBadge.setTextColor(fg)
        (headerSyncBadge.background as? GradientDrawable)?.setColor(
            Color.argb(38, Color.red(fg), Color.green(fg), Color.blue(fg)),
        )
    }

    private fun refreshSyncViews() {
        val st = cloudSync.getStatus()
        if (st.isConnected) {
            refreshSyncBadge("Drive · Sync", R.color.green)
            driveStatusBadge.text = "Connected"
            val fg = UiHelpers.c(this, R.color.green)
            driveStatusBadge.setTextColor(fg)
            (driveStatusBadge.background as? GradientDrawable)?.setColor(
                Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)),
            )
            driveAccountText.text = if (st.email.isNotEmpty()) {
                "Signed in as ${st.email} (private App Data folder)"
            } else {
                "Connected to Google Drive App Data folder"
            }
            driveSummaryText.text = when {
                st.lastError.isNotEmpty() -> "Last error: ${st.lastError}"
                st.lastSyncAt.isNotEmpty() -> "Last sync ${st.lastSyncAt} · ${st.lastSyncSummary}"
                else -> "Ready to sync"
            }
            driveConnectBtn.visibility = View.GONE
            driveSyncNowBtn.visibility = View.VISIBLE
            driveDisconnectBtn.visibility = View.VISIBLE
        } else {
            refreshSyncBadge("Cloud Off", R.color.ink_secondary)
            driveStatusBadge.text = "Not Connected"
            val fg = UiHelpers.c(this, R.color.ink_secondary)
            driveStatusBadge.setTextColor(fg)
            (driveStatusBadge.background as? GradientDrawable)?.setColor(
                Color.argb(40, Color.red(fg), Color.green(fg), Color.blue(fg)),
            )
            driveAccountText.text = "Sync problems, timer & sessions across Desktop and Android using your own Google Drive."
            driveSummaryText.text = st.lastError.ifEmpty {
                if (GoogleAuth.hasBuiltinCredentials() || st.clientId.isNotEmpty()) {
                    "OAuth Client ID ready — tap Sign in with Google Drive."
                } else {
                    "Paste your Google Cloud Desktop OAuth Client ID below, then sign in."
                }
            }
            driveConnectBtn.visibility = View.VISIBLE
            driveSyncNowBtn.visibility = View.GONE
            driveDisconnectBtn.visibility = View.GONE
        }
        driveOauthFieldsBox.visibility = if (showOauthFields) View.VISIBLE else View.GONE

        val settings = db.getSettings()
        goalMinutesText.text = TimeFmt.formatDuration(settings.goalStudyMin)
        soundSwitch.isChecked = db.getMeta("sound_enabled") != "0"
    }

    private fun refreshAllDataViews() {
        refreshTimerTopics()
        renderTimerSnapshot(latestTimer)
        refreshTodayViews()
        refreshQueueList()
        refreshSyncViews()
    }
}
