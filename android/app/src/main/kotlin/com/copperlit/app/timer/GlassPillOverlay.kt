package com.copperlit.app.timer

import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.graphics.PixelFormat
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import android.text.TextUtils
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.WindowManager
import android.widget.LinearLayout
import android.widget.TextView
import com.copperlit.app.MainActivity
import com.copperlit.app.data.CopperlitDb
import com.copperlit.app.model.TimerSnapshot
import com.copperlit.app.model.parseHexColorOrDefault
import kotlin.math.abs

/**
 * Floating translucent glass pill rendered via WindowManager overlay beside the front camera cutout
 * (or user-dragged position) while a focus timer is running.
 */
class GlassPillOverlay(
    context: Context,
    private val db: CopperlitDb,
    private val onToggleTimer: () -> Unit,
) {
    private val appContext = context.applicationContext
    private val wm = appContext.getSystemService(Context.WINDOW_SERVICE) as WindowManager
    private val handler = Handler(Looper.getMainLooper())

    private var rootView: LinearLayout? = null
    private var dotView: View? = null
    private var clockView: TextView? = null
    private var subView: TextView? = null
    private var layoutParams: WindowManager.LayoutParams? = null
    private var lastPositionKey: String = ""
    private var lastClickThrough: Boolean = false
    private var attached = false

    private val density = appContext.resources.displayMetrics.density
    private fun dp(v: Int): Int = (v * density).toInt()

    private fun openApp() {
        val intent = Intent(appContext, MainActivity::class.java).apply {
            addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        }
        runCatching { appContext.startActivity(intent) }
    }

    private var lastTapUpMs = 0L
    private val singleTapRunnable = Runnable { openApp() }

    fun update(snap: TimerSnapshot) {
        val pillEnabled = db.getMeta(META_ENABLED) == "1"
        val showPaused = db.getMeta(META_WHEN_PAUSED) == "1"
        val shouldShow = pillEnabled &&
            snap.key.isNotBlank() &&
            (snap.running || (showPaused && snap.totalMs > 0L)) &&
            canDrawOverlays(appContext)

        if (!shouldShow) {
            hide()
            return
        }

        val posPreset = db.getMeta(META_POSITION).ifEmpty { POS_RIGHT_CAMERA }
        val clickThrough = db.getMeta(META_CLICK_THROUGH) == "1"

        ensureAttached(clickThrough)
        val view = rootView ?: return
        val params = layoutParams ?: return

        bindContent(snap, posPreset)

        if (clickThrough != lastClickThrough) {
            lastClickThrough = clickThrough
            params.flags = buildWindowFlags(clickThrough)
        }

        val posKey = "$posPreset|${snap.running}|${snap.overtime}"
        if (posPreset != POS_CUSTOM && posKey != lastPositionKey) {
            lastPositionKey = posKey
            positionView(view, params, posPreset)
        } else if (posPreset == POS_CUSTOM && lastPositionKey != posKey) {
            lastPositionKey = posKey
            positionView(view, params, posPreset)
        }

        if (attached) {
            runCatching { wm.updateViewLayout(view, params) }
                .onFailure {
                    attached = false
                    rootView = null
                    layoutParams = null
                }
        }
    }

    fun repositionForConfigChange() {
        val view = rootView ?: return
        val params = layoutParams ?: return
        if (!attached) return
        val posPreset = db.getMeta(META_POSITION).ifEmpty { POS_RIGHT_CAMERA }
        positionView(view, params, posPreset)
        runCatching { wm.updateViewLayout(view, params) }
    }

    fun hide() {
        handler.removeCallbacks(singleTapRunnable)
        val view = rootView
        if (attached && view != null) {
            runCatching { wm.removeViewImmediate(view) }
        }
        attached = false
        rootView = null
        dotView = null
        clockView = null
        subView = null
        layoutParams = null
        lastPositionKey = ""
    }

    private fun buildWindowFlags(clickThrough: Boolean): Int {
        var f = WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE or
            WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN or
            WindowManager.LayoutParams.FLAG_LAYOUT_NO_LIMITS
        if (clickThrough) {
            f = f or WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE
        }
        return f
    }

    private fun ensureAttached(clickThrough: Boolean) {
        if (attached && rootView != null && layoutParams != null) return
        lastClickThrough = clickThrough

        val pill = LinearLayout(appContext).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(9), dp(4), dp(10), dp(4))
            elevation = dp(6).toFloat()
        }
        val dot = View(appContext).apply {
            val sz = dp(7)
            layoutParams = LinearLayout.LayoutParams(sz, sz).apply { marginEnd = dp(6) }
        }
        val clock = TextView(appContext).apply {
            textSize = 12.5f
            setTextColor(0xFFEEF2F7.toInt())
            setTypeface(typeface, Typeface.BOLD)
            fontFeatureSettings = "tnum"
            maxLines = 1
        }
        val sub = TextView(appContext).apply {
            textSize = 11f
            setTextColor(0xFF9AA7B8.toInt())
            maxLines = 1
            maxWidth = dp(96)
            ellipsize = TextUtils.TruncateAt.END
            visibility = View.GONE
            layoutParams = LinearLayout.LayoutParams(
                LinearLayout.LayoutParams.WRAP_CONTENT,
                LinearLayout.LayoutParams.WRAP_CONTENT,
            ).apply { marginStart = dp(6) }
        }
        pill.addView(dot)
        pill.addView(clock)
        pill.addView(sub)

        val params = WindowManager.LayoutParams(
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.WRAP_CONTENT,
            WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
            buildWindowFlags(clickThrough),
            PixelFormat.TRANSLUCENT,
        ).apply {
            gravity = Gravity.TOP or Gravity.START
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_ALWAYS
            } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
                layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES
            }
        }

        attachTouchHandler(pill, params)

        rootView = pill
        dotView = dot
        clockView = clock
        subView = sub
        layoutParams = params

        val posPreset = db.getMeta(META_POSITION).ifEmpty { POS_RIGHT_CAMERA }
        lastPositionKey = ""
        positionView(pill, params, posPreset)

        attached = runCatching {
            wm.addView(pill, params)
            true
        }.getOrElse {
            rootView = null
            dotView = null
            clockView = null
            subView = null
            layoutParams = null
            false
        }
    }

    private fun bindContent(snap: TimerSnapshot, posPreset: String) {
        val accent = when {
            snap.overtime -> 0xFFEF4444.toInt()
            !snap.running -> 0xFFF59E0B.toInt()
            else -> parseHexColorOrDefault(snap.color, 0xFF38BDF8.toInt())
        }
        val fill = 0xDE0C1018.toInt()
        val border = Color.argb(175, Color.red(accent), Color.green(accent), Color.blue(accent))

        rootView?.background = GradientDrawable().apply {
            cornerRadius = dp(999).toFloat()
            setColor(fill)
            setStroke(dp(1), border)
        }
        dotView?.background = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(accent)
        }
        clockView?.text = snap.clockText
        clockView?.setTextColor(if (snap.overtime) 0xFFFECACA.toInt() else 0xFFEEF2F7.toInt())

        val showSub = posPreset == POS_BELOW_CAMERA || posPreset == POS_CUSTOM
        subView?.visibility = if (showSub && snap.title.isNotBlank()) View.VISIBLE else View.GONE
        if (showSub) {
            subView?.text = snap.title
        }
    }

    private fun positionView(view: View, params: WindowManager.LayoutParams, preset: String) {
        val uns = View.MeasureSpec.makeMeasureSpec(0, View.MeasureSpec.UNSPECIFIED)
        view.measure(uns, uns)
        val pillW = view.measuredWidth.coerceAtLeast(dp(64))
        val pillH = view.measuredHeight.coerceAtLeast(dp(26))

        val (screenW, screenH, cutoutInfo) = readDisplayMetricsAndCutout()
        val customX = db.getMeta(META_CUSTOM_X).toIntOrNull() ?: -1
        val customY = db.getMeta(META_CUSTOM_Y).toIntOrNull() ?: -1

        val (x, y) = computePillPosition(
            preset = preset,
            screenW = screenW,
            screenH = screenH,
            pillW = pillW,
            pillH = pillH,
            cutoutLeft = cutoutInfo.left,
            cutoutTop = cutoutInfo.top,
            cutoutRight = cutoutInfo.right,
            cutoutBottom = cutoutInfo.bottom,
            hasCutout = cutoutInfo.hasCutout,
            safeInsetTop = cutoutInfo.safeTop,
            gapPx = dp(6),
            edgeMarginPx = dp(8),
            customX = customX,
            customY = customY,
        )
        params.x = x
        params.y = y
    }

    private data class CutoutGeometry(
        val left: Int,
        val top: Int,
        val right: Int,
        val bottom: Int,
        val hasCutout: Boolean,
        val safeTop: Int,
    )

    private fun readDisplayMetricsAndCutout(): Triple<Int, Int, CutoutGeometry> {
        val statusFallback = run {
            val resId = appContext.resources.getIdentifier("status_bar_height", "dimen", "android")
            if (resId > 0) appContext.resources.getDimensionPixelSize(resId) else dp(28)
        }
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.R) {
            val wmMetrics = wm.currentWindowMetrics
            val bounds = wmMetrics.bounds
            val cutout = wmMetrics.windowInsets.displayCutout
            val safeTop = cutout?.safeInsetTop?.takeIf { it > 0 } ?: statusFallback
            val topRect = cutout?.boundingRects
                ?.filter { it.height() > 0 && it.width() > 0 && it.top <= safeTop + dp(12) }
                ?.minByOrNull { it.top }
            val geo = if (topRect != null) {
                CutoutGeometry(topRect.left, topRect.top, topRect.right, topRect.bottom, true, safeTop)
            } else {
                CutoutGeometry(0, 0, 0, 0, false, safeTop)
            }
            return Triple(bounds.width(), bounds.height(), geo)
        }
        val dm = appContext.resources.displayMetrics
        return Triple(
            dm.widthPixels,
            dm.heightPixels,
            CutoutGeometry(0, 0, 0, 0, false, statusFallback),
        )
    }

    @android.annotation.SuppressLint("ClickableViewAccessibility")
    private fun attachTouchHandler(view: View, params: WindowManager.LayoutParams) {
        var startX = 0
        var startY = 0
        var touchStartX = 0f
        var touchStartY = 0f
        var dragged = false
        val slopPx = dp(8).toFloat()

        view.setOnTouchListener { v, ev ->
            when (ev.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    startX = params.x
                    startY = params.y
                    touchStartX = ev.rawX
                    touchStartY = ev.rawY
                    dragged = false
                    true
                }
                MotionEvent.ACTION_MOVE -> {
                    val dx = ev.rawX - touchStartX
                    val dy = ev.rawY - touchStartY
                    if (!dragged && (abs(dx) > slopPx || abs(dy) > slopPx)) {
                        dragged = true
                        handler.removeCallbacks(singleTapRunnable)
                    }
                    if (dragged) {
                        val (screenW, screenH, _) = readDisplayMetricsAndCutout()
                        val maxX = (screenW - v.width - dp(4)).coerceAtLeast(0)
                        val maxY = (screenH - v.height - dp(4)).coerceAtLeast(0)
                        params.x = (startX + dx.toInt()).coerceIn(dp(4), maxX)
                        params.y = (startY + dy.toInt()).coerceIn(0, maxY)
                        runCatching { wm.updateViewLayout(v, params) }
                    }
                    true
                }
                MotionEvent.ACTION_UP -> {
                    if (dragged) {
                        db.setMeta(META_POSITION, POS_CUSTOM)
                        db.setMeta(META_CUSTOM_X, params.x.toString())
                        db.setMeta(META_CUSTOM_Y, params.y.toString())
                    } else {
                        val now = SystemClock.uptimeMillis()
                        if (now - lastTapUpMs <= 280L) {
                            handler.removeCallbacks(singleTapRunnable)
                            lastTapUpMs = 0L
                            onToggleTimer()
                        } else {
                            lastTapUpMs = now
                            handler.postDelayed(singleTapRunnable, 280L)
                        }
                    }
                    true
                }
                MotionEvent.ACTION_CANCEL -> {
                    handler.removeCallbacks(singleTapRunnable)
                    true
                }
                else -> false
            }
        }
    }

    companion object {
        const val META_ENABLED = "pill_enabled"
        const val META_POSITION = "pill_position"
        const val META_CUSTOM_X = "pill_pos_x"
        const val META_CUSTOM_Y = "pill_pos_y"
        const val META_CLICK_THROUGH = "pill_click_through"
        const val META_WHEN_PAUSED = "pill_when_paused"

        const val POS_RIGHT_CAMERA = "right_camera"
        const val POS_LEFT_CAMERA = "left_camera"
        const val POS_BELOW_CAMERA = "below_camera"
        const val POS_CUSTOM = "custom"

        fun canDrawOverlays(context: Context): Boolean = Settings.canDrawOverlays(context)

        /**
         * Pure coordinate calculator shared with JVM unit tests.
         */
        fun computePillPosition(
            preset: String,
            screenW: Int,
            screenH: Int,
            pillW: Int,
            pillH: Int,
            cutoutLeft: Int,
            cutoutTop: Int,
            cutoutRight: Int,
            cutoutBottom: Int,
            hasCutout: Boolean,
            safeInsetTop: Int,
            gapPx: Int,
            edgeMarginPx: Int,
            customX: Int,
            customY: Int,
        ): Pair<Int, Int> {
            val maxX = (screenW - pillW - edgeMarginPx).coerceAtLeast(edgeMarginPx)
            val maxY = (screenH - pillH - edgeMarginPx).coerceAtLeast(0)

            if (preset == POS_CUSTOM && customX >= 0 && customY >= 0) {
                return customX.coerceIn(edgeMarginPx, maxX) to customY.coerceIn(0, maxY)
            }

            val belowY = (safeInsetTop + gapPx).coerceIn(gapPx, maxY)
            val centeredX = ((screenW - pillW) / 2).coerceIn(edgeMarginPx, maxX)
            if (preset == POS_BELOW_CAMERA) {
                return centeredX to belowY
            }

            if (!hasCutout) {
                val topY = ((safeInsetTop - pillH) / 2).coerceIn(gapPx / 2, maxY)
                return when (preset) {
                    POS_LEFT_CAMERA -> edgeMarginPx to topY
                    else -> maxX to topY
                }
            }

            val cutoutMidY = (cutoutTop + cutoutBottom) / 2
            val centeredY = (cutoutMidY - pillH / 2).coerceIn(gapPx / 2, maxY)
            val rightCandidate = cutoutRight + gapPx
            val leftCandidate = cutoutLeft - gapPx - pillW
            val fitsRight = rightCandidate + pillW + edgeMarginPx <= screenW
            val fitsLeft = leftCandidate >= edgeMarginPx

            return when (preset) {
                POS_LEFT_CAMERA -> when {
                    fitsLeft -> leftCandidate to centeredY
                    fitsRight -> rightCandidate to centeredY
                    else -> centeredX to belowY
                }
                else -> when {
                    fitsRight -> rightCandidate to centeredY
                    fitsLeft -> leftCandidate to centeredY
                    else -> centeredX to belowY
                }
            }
        }
    }
}
