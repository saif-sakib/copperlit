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
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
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
import com.copperlit.app.cf.CodeforcesSyncService
import com.copperlit.app.cf.ProblemPlanner
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.*
import com.copperlit.app.sync.CloudSyncManager
import com.copperlit.app.sync.InstantSyncCoordinator
import com.copperlit.app.sync.PlayAuthOutcome
import com.copperlit.app.timer.GlassPillOverlay
import com.copperlit.app.timer.TimerService
import com.copperlit.app.ui.FocusAmbientActivity
import com.copperlit.app.ui.common.Dialogs
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.tabs.QueueTabView
import com.copperlit.app.ui.tabs.SettingsTabView
import com.copperlit.app.ui.tabs.TimerTabView
import com.copperlit.app.ui.tabs.TodayTabView
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.nio.charset.StandardCharsets
import java.util.UUID

private const val META_ASKED_COUNTDOWN_NOTIFICATIONS = "asked_countdown_notifications"

class MainActivity :
    AppCompatActivity(),
    TimerTabView.Callbacks,
    TodayTabView.Callbacks,
    QueueTabView.Callbacks,
    SettingsTabView.Callbacks {

    private enum class Tab { TIMER, TODAY, QUEUE, SETTINGS }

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
    private var cfSyncBusy = false
    private var launchCfChecked = false
    private var lastLiveBannerVisualKey = ""
    private var pendingOverlayEnable = false

    private val mainHandler = Handler(Looper.getMainLooper())

    private class NavItemView(
        val root: LinearLayout,
        val pillBg: View,
        val icon: ImageView,
        val label: TextView,
    )

    // Shell, Header, Live Banner & Bottom Nav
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

    // Tab Views
    private lateinit var timerTabView: TimerTabView
    private lateinit var todayTabView: TodayTabView
    private lateinit var queueTabView: QueueTabView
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
                if (timerUpdated) timerService?.reloadFromDb()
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
        mainHandler.removeCallbacksAndMessages(null)
        badgeObserverJob?.cancel()
        db.close()
        super.onDestroy()
    }

    // -------------------------------------------------------------------------
    // Root Shell & Navigation
    // -------------------------------------------------------------------------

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
        timerTabView = TimerTabView(this, this)
        todayTabView = TodayTabView(this, this)
        queueTabView = QueueTabView(this, this)
        settingsTabView = SettingsTabView(this, this)
        tabContainers[Tab.TIMER] = timerTabView
        tabContainers[Tab.TODAY] = todayTabView
        tabContainers[Tab.QUEUE] = queueTabView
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
            if (spec.tab == Tab.TIMER) {
                val dotView = UiHelpers.makeDot(this, UiHelpers.c(this, R.color.green), sizeDp = 7).apply {
                    visibility = View.GONE
                    layoutParams = FrameLayout.LayoutParams(UiHelpers.dp(this@MainActivity, 7), UiHelpers.dp(this@MainActivity, 7), Gravity.TOP or Gravity.END).apply {
                        topMargin = UiHelpers.dp(this@MainActivity, 2)
                        marginEnd = UiHelpers.dp(this@MainActivity, 8)
                    }
                }
                navTimerLiveDot = dotView
                pillFrame.addView(dotView)
            } else if (spec.tab == Tab.QUEUE) {
                val badgeView = TextView(this).apply {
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
            navItems[spec.tab] = NavItemView(itemRoot, pillBg, iconView, labelView)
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
    // Timer & Shell Live Banner
    // -------------------------------------------------------------------------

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
            timerTabView.triggerSaveHaptic()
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
        timerTabView.renderSnapshot(snap)
        val overtime = snap.overtime && !snap.onBreak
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
        if (::queueTabView.isInitialized) {
            queueTabView.setActiveTimerTarget(snap.kind, snap.key, snap.running)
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
    // TimerTabView.Callbacks
    // -------------------------------------------------------------------------

    override fun onToggleTimer() = handleToggleTimer()
    override fun onResetTimer() { timerService?.reset() }
    override fun onStartBreak() { timerService?.startBreak() }
    override fun onSetTimerMode(mode: String) { timerService?.setMode(mode) }
    override fun onSetLimitMinutes(minutes: Int) { timerService?.setLimitMinutes(minutes) }
    override fun onSaveSession(markSolved: Boolean) = saveTimerSession(markSolved)

    override fun onOpenActiveProblemOnCf() {
        val prob = db.getProblem(latestTimer.key) ?: return
        UiHelpers.openExternalUrl(this, prob.problemUrl.ifEmpty { cfProblemUrl(prob.contestId, prob.index) })
    }

    override fun onToggleGlassPill() {
        val active = db.getMeta(GlassPillOverlay.META_ENABLED) == "1" && GlassPillOverlay.canDrawOverlays(this)
        onTogglePill(!active)
    }

    override fun onSelectTopic(topicId: String) = selectTimerTarget(KIND_TOPIC, topicId)

    override fun onCreateTopic(name: String, category: String, color: String) {
        val created = db.createTopic(name, category, color)
        selectTimerTarget(KIND_TOPIC, created.id)
        refreshTimerTopics()
        syncCoordinator.notifyLocalChange(fast = false)
    }

    override fun onUpdateTopic(topicId: String, name: String, category: String, color: String) {
        db.updateTopic(topicId, name, category, color)
        timerService?.reloadFromDb()
        refreshTimerTopics()
        refreshTodayViews()
        syncCoordinator.notifyLocalChange(fast = false)
    }

    override fun onDeleteTopic(topicId: String) {
        db.deleteTopic(topicId)
        timerService?.reloadFromDb()
        refreshTimerTopics()
        refreshTodayViews()
        syncCoordinator.notifyLocalChange(fast = false)
    }

    // -------------------------------------------------------------------------
    // TodayTabView.Callbacks
    // -------------------------------------------------------------------------

    override fun onRequestLogStudy() {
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

    override fun onDeleteSession(clientId: String) {
        db.deleteStudySession(clientId)
        refreshAllDataViews()
        timerService?.reloadFromDb()
        syncCoordinator.notifyLocalChange(fast = false)
    }

    // -------------------------------------------------------------------------
    // QueueTabView.Callbacks
    // -------------------------------------------------------------------------

    override fun onQuickSetupHandle(handle: String) {
        val cur = db.getSettings()
        db.saveSettings(cur.copy(handle = handle))
        syncCoordinator.notifyLocalChange(fast = false)
        onSyncCodeforcesNow()
    }

    override fun onSyncCodeforces() {
        if (db.getSettings().handle.isBlank()) {
            selectTab(Tab.SETTINGS)
            UiHelpers.toast(this, "Set your Codeforces handle first")
        } else {
            onSyncCodeforcesNow()
        }
    }

    override fun onAddProblem() {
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
    }

    override fun onReplanDeadlines() = onReplanDeadlines(ProblemPlanner.ScheduleMode.ALL)

    override fun onOpenProblemDetail(problem: Problem) {
        Dialogs.showProblemDetailDialog(
            context = this,
            problem = problem,
            onSave = { notes, deadline, status ->
                db.updateProblemDetails(problem.key, notes, deadline, status)
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this, "Updated ${problem.key}")
            },
            onStartTimer = { selectTimerTarget(KIND_PROBLEM, problem.key) },
            onOpenCf = { UiHelpers.openExternalUrl(this, problem.problemUrl.ifEmpty { cfProblemUrl(problem.contestId, problem.index) }) },
            onDelete = {
                db.deleteProblem(problem.key)
                timerService?.reloadFromDb()
                refreshAllDataViews()
                syncCoordinator.notifyLocalChange(fast = false)
                UiHelpers.toast(this, "Deleted ${problem.key}")
            },
        )
    }

    override fun onUpdateProblemStatus(problemKey: String, newStatus: String) {
        db.updateProblemStatus(problemKey, newStatus)
        refreshQueueList()
        refreshTodayViews()
        syncCoordinator.notifyLocalChange(fast = false)
    }

    override fun onStartProblemTimer(problem: Problem) = selectTimerTarget(KIND_PROBLEM, problem.key)

    override fun onOpenProblemBrowser(problem: Problem) {
        UiHelpers.openExternalUrl(this, problem.problemUrl.ifEmpty { cfProblemUrl(problem.contestId, problem.index) })
    }

    override fun onSortChanged(sort: String) = refreshQueueList()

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

    private fun refreshTimerPillButton() {
        val active = db.getMeta(GlassPillOverlay.META_ENABLED) == "1" && GlassPillOverlay.canDrawOverlays(this)
        timerTabView.bindGlassPillState(active)
    }

    private fun refreshTimerTopics() {
        timerTabView.bindTopics(db.listStudyTopics(), latestTimer.kind, latestTimer.key)
    }

    private fun refreshTodayViews() {
        val stats = db.computeStats()
        todayTabView.bind(stats)
        updateQueueDueBadge(stats.dueTodayCount + stats.overdueCount, stats.overdueCount)
    }

    private fun refreshQueueList() {
        val cfg = db.getSettings()
        val (dueCount, overdueCount) = queueTabView.bind(
            allProblems = db.listProblems(queueTabView.currentSort),
            handleConfigured = cfg.handle.isNotBlank(),
            cfSyncBusy = cfSyncBusy,
            activeKind = latestTimer.kind,
            activeKey = latestTimer.key,
            activeRunning = latestTimer.running,
        )
        updateQueueDueBadge(dueCount, overdueCount)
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
        timerTabView.renderSnapshot(latestTimer)
        refreshTodayViews()
        refreshQueueList()
        refreshSyncViews()
        refreshSettingsViews()
    }
}
