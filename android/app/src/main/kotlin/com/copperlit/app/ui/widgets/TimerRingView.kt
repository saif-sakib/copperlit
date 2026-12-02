package com.copperlit.app.ui.widgets

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.RectF
import android.util.AttributeSet
import android.view.View
import android.view.animation.DecelerateInterpolator
import androidx.core.content.ContextCompat
import com.copperlit.app.R
import kotlin.math.abs
import kotlin.math.cos
import kotlin.math.min
import kotlin.math.sin

/**
 * Circular focus ring with ambient glow, inner dial guide, break aura, and smooth transitions.
 */
class TimerRingView @JvmOverloads constructor(
    context: Context,
    attrs: AttributeSet? = null,
    defStyleAttr: Int = 0
) : View(context, attrs, defStyleAttr) {

    private var targetFraction: Float = 0f
    private var displayFraction: Float = 0f
    private var ringColor: Int = ContextCompat.getColor(context, R.color.accent)
    private var overtime: Boolean = false
    private var running: Boolean = false
    private var onBreak: Boolean = false
    private var animator: ValueAnimator? = null

    private val density = resources.displayMetrics.density
    private val rect = RectF()

    private val innerDialPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = 0x09FFFFFF
    }

    private val trackPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 10f * density
        color = ContextCompat.getColor(context, R.color.surface2)
    }

    private val innerGuidePaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 1.5f * density
        color = 0xFF243146.toInt()
        pathEffect = DashPathEffect(floatArrayOf(4f * density, 5f * density), 0f)
    }

    private val glowPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 18f * density
        strokeCap = Paint.Cap.ROUND
    }

    private val progressPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeWidth = 10f * density
        strokeCap = Paint.Cap.ROUND
        color = ringColor
    }

    private val tipPaint = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.FILL
        color = 0xFFF8FAFC.toInt()
    }

    fun setState(
        fraction: Float,
        colorInt: Int,
        isOvertime: Boolean,
        running: Boolean = false,
        onBreak: Boolean = false,
    ) {
        val clamped = fraction.coerceIn(0f, 1f)
        val resolvedColor = when {
            onBreak -> ContextCompat.getColor(context, R.color.copper)
            isOvertime -> ContextCompat.getColor(context, R.color.red)
            else -> colorInt
        }
        if (targetFraction == clamped &&
            ringColor == resolvedColor &&
            overtime == isOvertime &&
            this.running == running &&
            this.onBreak == onBreak
        ) {
            return
        }
        val prevFraction = displayFraction
        targetFraction = clamped
        ringColor = resolvedColor
        overtime = isOvertime
        this.running = running
        this.onBreak = onBreak

        val delta = abs(clamped - prevFraction)
        if (isAttachedToWindow && !onBreak && !isOvertime && delta in 0.004f..0.95f) {
            animator?.cancel()
            animator = ValueAnimator.ofFloat(prevFraction, clamped).apply {
                duration = 260L
                interpolator = DecelerateInterpolator()
                addUpdateListener {
                    displayFraction = it.animatedValue as Float
                    invalidate()
                }
                start()
            }
        } else {
            animator?.cancel()
            animator = null
            displayFraction = clamped
            invalidate()
        }
    }

    override fun onDetachedFromWindow() {
        animator?.cancel()
        animator = null
        super.onDetachedFromWindow()
    }

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        val w = width - paddingLeft - paddingRight
        val h = height - paddingTop - paddingBottom
        if (w <= 0 || h <= 0) return

        val diameter = min(w, h).toFloat()
        val glowPad = (glowPaint.strokeWidth - trackPaint.strokeWidth) / 2f
        val insetStroke = trackPaint.strokeWidth / 2f + glowPad
        val left = paddingLeft + (w - diameter) / 2f + insetStroke
        val top = paddingTop + (h - diameter) / 2f + insetStroke
        val size = diameter - insetStroke * 2f
        if (size <= 0f) return

        rect.set(left, top, left + size, top + size)
        val cx = rect.centerX()
        val cy = rect.centerY()
        val radius = rect.width() / 2f

        val innerInset = 12f * density
        if (radius > innerInset) {
            canvas.drawCircle(cx, cy, radius - innerInset, innerDialPaint)
        }
        canvas.drawOval(rect, trackPaint)

        if (radius > innerInset) {
            canvas.drawCircle(cx, cy, radius - innerInset, innerGuidePaint)
        }

        val glowAlpha = when {
            onBreak -> 76
            running -> 56
            else -> 38
        }
        glowPaint.color = Color.argb(glowAlpha, Color.red(ringColor), Color.green(ringColor), Color.blue(ringColor))

        if (onBreak) {
            canvas.drawArc(rect, -90f, 360f, false, glowPaint)
            progressPaint.color = Color.argb(175, Color.red(ringColor), Color.green(ringColor), Color.blue(ringColor))
            canvas.drawArc(rect, -90f, 360f, false, progressPaint)
            return
        }

        progressPaint.color = ringColor
        if (overtime) {
            canvas.drawArc(rect, -90f, 360f, false, glowPaint)
            canvas.drawArc(rect, -90f, 360f, false, progressPaint)
        } else if (displayFraction > 0.002f) {
            val sweep = 360f * displayFraction
            canvas.drawArc(rect, -90f, sweep, false, glowPaint)
            canvas.drawArc(rect, -90f, sweep, false, progressPaint)

            if (sweep in 8f..352f) {
                val rad = Math.toRadians((-90.0 + sweep))
                val tipX = cx + (radius * cos(rad)).toFloat()
                val tipY = cy + (radius * sin(rad)).toFloat()
                canvas.drawCircle(tipX, tipY, 3.2f * density, tipPaint)
            }
        }
    }
}
