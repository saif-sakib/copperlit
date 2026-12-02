package com.copperlit.app.timer

import android.content.Context
import android.content.Intent
import android.graphics.PixelFormat
import android.graphics.Point
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.hardware.display.DisplayManager
import android.hardware.input.InputManager
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.provider.Settings
import android.util.Log
import android.view.Display
import android.view.DisplayCutout
import android.view.GestureDetector
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.WindowInsets
import android.view.WindowManager
import androidx.annotation.RequiresApi
import androidx.appcompat.widget.AppCompatTextView
import com.copperlit.app.MainActivity
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.TimerSnapshot
import kotlin.math.abs
import kotlin.math.roundToInt

/** Floating timer anchored to the display rather than the current activity. */
class GlassPillOverlay(
    context: Context,
    private val db: CopperlitDb,
    private val onToggleTimer: () -> Unit,
) {
    private val appContext = context.applicationContext
    private val displayManager = appContext.getSystemService(DisplayManager::class.java)
    private val display = checkNotNull(displayManager.getDisplay(Display.DEFAULT_DISPLAY))
    private val displayContext = appContext.createDisplayContext(display)
    private val windowContext = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
        displayContext.createWindowContext(WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY, null)
    } else {
        displayContext
    }
    private val wm = windowContext.getSystemService(WindowManager::class.java)
    private val handler = Handler(Looper.getMainLooper())

    private var preferences = readPreferences()
    private var geometry: PillDisplay? = null
    private var snapshot: TimerSnapshot? = null
    private var window: PillWindow? = null
    private var drag: Drag? = null
    val isVisible: Boolean get() = window != null

    private val displayListener = object : DisplayManager.DisplayListener {
        override fun onDisplayAdded(displayId: Int) = Unit
        override fun onDisplayRemoved(displayId: Int) = Unit
        override fun onDisplayChanged(displayId: Int) {
            if (displayId != display.displayId) return
            val current = readDisplay()
            if (current != geometry) {
                geometry = current
                snapshot?.let { update(it) }
            }
        }
    }

    init {
        displayManager.registerDisplayListener(displayListener, handler)
    }

    private fun dp(value: Int): Int =
        (value * windowContext.resources.displayMetrics.density).roundToInt()

    fun refreshSettings(snap: TimerSnapshot): Boolean {
        preferences = readPreferences()
        return update(snap)
    }

    /** Returns whether the overlay is visible. */
    fun update(snap: TimerSnapshot): Boolean {
        snapshot = snap
        if (!shouldShowPill(
                preferences.enabled,
                preferences.showPaused,
                snap.key,
                snap.running,
                snap.totalMs,
                snap.onBreak,
                canDrawOverlays(appContext),
            )
        ) {
            detach()
            return false
        }

        val display = geometry ?: readDisplay().also { geometry = it }
        val existing = window
        val pill = existing ?: createWindow()
        pill.view.bind(snap)

        val layout = LayoutKey(display, snap.visibleClockText.length, preferences.customPosition, drag)
        val touchChanged = preferences.clickThrough != pill.clickThrough
        if (touchChanged) {
            pill.clickThrough = preferences.clickThrough
            pill.view.isClickable = !pill.clickThrough
            applyWindowFlags(pill.params)
        }

        val layoutChanged = pill.layout != layout
        if (layoutChanged) {
            layoutPill(pill, layout)
            pill.layout = layout
        }

        return try {
            if (existing == null) {
                wm.addView(pill.view, pill.params)
                window = pill
            } else if (layoutChanged || touchChanged) {
                wm.updateViewLayout(pill.view, pill.params)
            }
            true
        } catch (e: RuntimeException) {
            Log.w(TAG, "Unable to show Glass Pill", e)
            detach()
            false
        }
    }

    fun repositionForConfigChange() {
        geometry = null
        // Recreate text views to apply changes to display density and font size.
        detach()
        snapshot?.let { update(it) }
    }

    fun close() {
        displayManager.unregisterDisplayListener(displayListener)
        snapshot = null
        detach()
    }

    private fun detach() {
        drag = null
        val pill = window ?: return
        window = null
        runCatching { wm.removeViewImmediate(pill.view) }
    }

    @android.annotation.SuppressLint("RtlHardcoded")
    private fun createWindow(): PillWindow {
        val view = PillView(windowContext)
        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
            0,
            PixelFormat.TRANSLUCENT,
        ).apply {
            // Saved positions are in physical screen coordinates.
            gravity = Gravity.TOP or Gravity.LEFT
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
                setFitInsetsTypes(0)
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }
        applyWindowFlags(params)
        val pill = PillWindow(view, params, preferences.clickThrough)
        attachTouchHandler(pill)
        view.isClickable = !pill.clickThrough
        return pill
    }

    private fun applyWindowFlags(params: WindowManager.LayoutParams) {
        params.flags = WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN
        params.alpha = 1f
        if (preferences.clickThrough) {
            params.flags = params.flags or WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val input = appContext.getSystemService(InputManager::class.java)
                params.alpha = input.maximumObscuringOpacityForTouch
            }
        }
    }

    private fun layoutPill(pill: PillWindow, layout: LayoutKey) {
        val display = layout.display
        val edge = dp(8)
        val view = pill.view
        val maxWidth = (display.safeArea.width - 2 * edge).coerceAtLeast(1)
        view.measure(
            View.MeasureSpec.makeMeasureSpec(maxWidth, View.MeasureSpec.AT_MOST),
            View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED),
        )
        val custom = layout.drag?.let {
            PillPoint(
                (it.x - it.anchorX * view.measuredWidth).roundToInt(),
                (it.y - it.anchorY * view.measuredHeight).roundToInt(),
            )
        } ?: layout.customPosition
        val position = GlassPillLayout.position(
            display, view.measuredWidth, view.measuredHeight, edge, dp(6), custom,
        )
        pill.params.apply {
            width = view.measuredWidth
            height = view.measuredHeight
            x = position.x
            y = position.y
        }
    }

    private fun readDisplay(): PillDisplay {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) return readWindowMetrics()

        @Suppress("DEPRECATION")
        val size = Point().also { display.getRealSize(it) }
        val statusBar = legacyInset("status_bar_height", dp(32))
        val navigationBar = legacyInset("navigation_bar_height", dp(24))
        val legacyArea = PillBounds(0, statusBar, size.x, size.y - navigationBar)
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.Q) return PillDisplay(legacyArea, null)

        val cutout = display.cutout ?: return PillDisplay(legacyArea, null)
        return PillDisplay(
            safeArea = PillBounds(
                cutout.safeInsetLeft,
                maxOf(statusBar, cutout.safeInsetTop),
                size.x - cutout.safeInsetRight,
                size.y - maxOf(navigationBar, cutout.safeInsetBottom),
            ),
            cameraCenterX = cameraCenterX(cutout),
        )
    }

    @RequiresApi(Build.VERSION_CODES.R)
    private fun readWindowMetrics(): PillDisplay {
        val metrics = wm.maximumWindowMetrics
        val bounds = metrics.bounds
        val windowInsets = metrics.windowInsets
        val insets = windowInsets.getInsetsIgnoringVisibility(
            WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout(),
        )
        val cutout = display.cutout ?: windowInsets.displayCutout
        return PillDisplay(
            safeArea = PillBounds(
                maxOf(insets.left, cutout?.safeInsetLeft ?: 0),
                maxOf(insets.top, cutout?.safeInsetTop ?: 0),
                bounds.width() - maxOf(insets.right, cutout?.safeInsetRight ?: 0),
                bounds.height() - maxOf(insets.bottom, cutout?.safeInsetBottom ?: 0),
            ),
            cameraCenterX = cameraCenterX(cutout),
        )
    }

    @RequiresApi(Build.VERSION_CODES.Q)
    private fun cameraCenterX(cutout: DisplayCutout?): Int? = cutout?.boundingRectTop
        ?.takeUnless { it.isEmpty }
        ?.centerX()

    @android.annotation.SuppressLint("DiscouragedApi", "InternalInsetResource")
    private fun legacyInset(name: String, fallback: Int): Int {
        val resources = windowContext.resources
        val id = resources.getIdentifier(name, "dimen", "android")
        return if (id != 0) resources.getDimensionPixelSize(id) else fallback
    }

    @android.annotation.SuppressLint("ClickableViewAccessibility")
    private fun attachTouchHandler(pill: PillWindow) {
        val view = pill.view
        val params = pill.params
        val slop = ViewConfiguration.get(windowContext).scaledTouchSlop
        var anchorX = 0f
        var anchorY = 0f
        var touchX = 0f
        var touchY = 0f
        val taps = GestureDetector(windowContext, object : GestureDetector.SimpleOnGestureListener() {
            override fun onDown(e: MotionEvent) = true

            override fun onSingleTapConfirmed(e: MotionEvent): Boolean =
                if (window === pill && !pill.clickThrough) view.performClick() else false

            override fun onDoubleTap(e: MotionEvent): Boolean {
                if (window === pill && !pill.clickThrough) onToggleTimer()
                return true
            }
        }).apply { setIsLongpressEnabled(false) }

        view.setOnClickListener {
            val intent = Intent(appContext, MainActivity::class.java).addFlags(
                Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP,
            )
            runCatching { appContext.startActivity(intent) }
        }
        view.setOnTouchListener { _, event ->
            when (event.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    anchorX = (event.x / view.width).coerceIn(0f, 1f)
                    anchorY = (event.y / view.height).coerceIn(0f, 1f)
                    touchX = event.rawX
                    touchY = event.rawY
                    taps.onTouchEvent(event)
                }
                MotionEvent.ACTION_MOVE -> {
                    val dx = event.rawX - touchX
                    val dy = event.rawY - touchY
                    if (drag != null || abs(dx) > slop || abs(dy) > slop) {
                        if (drag == null) {
                            val cancel = MotionEvent.obtain(event).apply { action = MotionEvent.ACTION_CANCEL }
                            taps.onTouchEvent(cancel)
                            cancel.recycle()
                        }
                        drag = Drag(event.rawX, event.rawY, anchorX, anchorY)
                        snapshot?.let { update(it) }
                    } else {
                        taps.onTouchEvent(event)
                    }
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    if (drag == null) {
                        taps.onTouchEvent(event)
                    } else {
                        if (event.actionMasked == MotionEvent.ACTION_UP) {
                            val position = PillPoint(params.x, params.y)
                            db.updateMeta(
                                META_CUSTOM_X to position.x.toString(),
                                META_CUSTOM_Y to position.y.toString(),
                            )
                            preferences = preferences.copy(customPosition = position)
                        }
                        drag = null
                        snapshot?.let { update(it) }
                    }
                }
                else -> taps.onTouchEvent(event)
            }
            true
        }
    }

    private fun readPreferences() = Preferences(
        enabled = db.getMeta(META_ENABLED) == "1",
        showPaused = db.getMeta(META_WHEN_PAUSED) != "0",
        clickThrough = db.getMeta(META_CLICK_THROUGH) == "1",
        customPosition = db.getMeta(META_CUSTOM_X).toIntOrNull()?.let { x ->
            db.getMeta(META_CUSTOM_Y).toIntOrNull()?.let { y -> PillPoint(x, y) }
        },
    )

    private data class Preferences(
        val enabled: Boolean,
        val showPaused: Boolean,
        val clickThrough: Boolean,
        val customPosition: PillPoint?,
    )

    private data class LayoutKey(
        val display: PillDisplay,
        val clockLength: Int,
        val customPosition: PillPoint?,
        val drag: Drag?,
    )

    private data class Drag(val x: Float, val y: Float, val anchorX: Float, val anchorY: Float)

    private class PillWindow(
        val view: PillView,
        val params: WindowManager.LayoutParams,
        var clickThrough: Boolean,
        var layout: LayoutKey? = null,
    )

    companion object {
        private const val TAG = "GlassPill"
        const val META_ENABLED = "pill_enabled"
        const val META_CUSTOM_X = "pill_pos_x"
        const val META_CUSTOM_Y = "pill_pos_y"
        const val META_CLICK_THROUGH = "pill_click_through"
        const val META_WHEN_PAUSED = "pill_when_paused"

        fun canDrawOverlays(context: Context): Boolean = Settings.canDrawOverlays(context)

        internal fun shouldShowPill(
            enabled: Boolean,
            showPaused: Boolean,
            key: String,
            running: Boolean,
            totalMs: Long,
            onBreak: Boolean,
            canDrawOverlays: Boolean,
        ): Boolean = enabled && canDrawOverlays &&
            (onBreak || (key.isNotBlank() && (running || (showPaused && totalMs > 0L))))
    }

    private enum class PillVisualState { FOCUS, BREAK, OVERTIME, PAUSED }

    private class PillView(context: Context) : AppCompatTextView(context) {
        private fun dp(value: Int): Int = (value * resources.displayMetrics.density).roundToInt()

        private val bgDrawable = GradientDrawable().apply {
            cornerRadius = dp(48).toFloat()
            setColor(0xEE132026.toInt())
            setStroke(dp(1), 0x5594A3B8)
        }

        private val dotDrawable = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(0xFF9AA7B8.toInt())
            val sz = dp(7)
            setBounds(0, 0, sz, sz)
        }

        private var visualState: PillVisualState? = null

        init {
            textSize = 13f
            typeface = Typeface.create("monospace", Typeface.BOLD)
            textDirection = View.TEXT_DIRECTION_LTR
            gravity = Gravity.CENTER_VERTICAL
            maxLines = 1
            isEmojiCompatEnabled = false
            includeFontPadding = false
            minimumHeight = dp(32)
            setPadding(dp(11), dp(6), dp(12), dp(6))
            elevation = dp(4).toFloat()
            background = bgDrawable
            compoundDrawablePadding = dp(7)
            setCompoundDrawablesRelative(dotDrawable, null, null, null)
        }

        fun bind(snap: TimerSnapshot) {
            val clock = snap.visibleClockText
            if (text != clock) text = clock

            val nextState = when {
                snap.onBreak -> PillVisualState.BREAK
                snap.overtime -> PillVisualState.OVERTIME
                !snap.running -> PillVisualState.PAUSED
                else -> PillVisualState.FOCUS
            }
            if (nextState != visualState) {
                visualState = nextState
                val (strokeCol, dotCol, textCol) = when (nextState) {
                    PillVisualState.FOCUS -> Triple(0x6638BDF8, 0xFF22C55E.toInt(), 0xFFF4F8F7.toInt())
                    PillVisualState.BREAK -> Triple(0x77F59E0B, 0xFFF59E0B.toInt(), 0xFFFFCA92.toInt())
                    PillVisualState.OVERTIME -> Triple(0x88EF4444.toInt(), 0xFFEF4444.toInt(), 0xFFFFB4AC.toInt())
                    PillVisualState.PAUSED -> Triple(0x5594A3B8, 0xFF9AA7B8.toInt(), 0xFFD0DEDB.toInt())
                }
                bgDrawable.setStroke(dp(1), strokeCol)
                dotDrawable.setColor(dotCol)
                setTextColor(textCol)
            }

            val label = when {
                snap.onBreak -> "Break"
                !snap.running -> "Paused"
                snap.overtime -> "Overtime"
                else -> "Focus"
            }
            contentDescription = "$label, $clock"
        }
    }
}
