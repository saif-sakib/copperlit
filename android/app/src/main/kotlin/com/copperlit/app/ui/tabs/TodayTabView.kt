package com.copperlit.app.ui.tabs

import android.content.Context
import android.graphics.Color
import android.graphics.drawable.GradientDrawable
import android.os.Handler
import android.os.Looper
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import com.copperlit.app.R
import com.copperlit.app.model.*
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.widgets.SevenDayChartView

/**
 * Today dashboard screen: KPI progress grid, today's breakdown, interactive 7-day chart, and recent sessions.
 */
class TodayTabView(
    context: Context,
    private val callbacks: Callbacks,
) : ScrollView(context) {

    interface Callbacks {
        fun onRequestLogStudy()
        fun onDeleteSession(clientId: String)
    }

    private val handler = Handler(Looper.getMainLooper())
    private var pendingDeleteSessionId: String? = null
    private var lastStats: DashboardStats? = null
    private val clearDeleteConfirm = Runnable {
        pendingDeleteSessionId = null
        lastStats?.let(::renderRecentSessions)
    }

    private val todayStudiedVal: TextView
    private val todayGoalSub: TextView
    private val todayGoalFill: View
    private val todaySolvedVal: TextView
    private val todaySolvedSub: TextView
    private val todaySolvedFill: View
    private val todayStudyStreakVal: TextView
    private val todayStudyStreakSub: TextView
    private val todaySolveStreakVal: TextView
    private val todaySolveStreakSub: TextView
    private val breakdownContainer: LinearLayout
    private val sevenDayChart: SevenDayChartView
    private val sevenDayDetailText: TextView
    private val sessionsContainer: LinearLayout

    init {
        val ctx = context
        val col = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(ctx, 14)
            setPadding(p, p, p, UiHelpers.dp(ctx, 24))
        }

        val kpiRow1 = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
        }
        val studiedCard = UiHelpers.makeCard(ctx, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 6)
            }
        }
        todayStudiedVal = UiHelpers.makeLabel(ctx, "0m", sizeSp = 21f, bold = true, tabular = true)
        todayGoalSub = UiHelpers.makeLabel(ctx, "Goal 2h", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        val todayGoalTrack = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            weightSum = 1f
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(ctx, 6)).apply {
                topMargin = UiHelpers.dp(ctx, 8)
            }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                setColor(UiHelpers.c(ctx, R.color.surface2))
            }
        }
        todayGoalFill = View(ctx).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 0f)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                setColor(UiHelpers.c(ctx, R.color.green))
            }
        }
        todayGoalTrack.addView(todayGoalFill)
        studiedCard.addView(makeKpiHeader(R.color.green, "STUDIED TODAY"))
        studiedCard.addView(UiHelpers.space(ctx, heightDp = 4))
        studiedCard.addView(todayStudiedVal)
        studiedCard.addView(todayGoalSub)
        studiedCard.addView(todayGoalTrack)

        val solvedCard = UiHelpers.makeCard(ctx, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginStart = UiHelpers.dp(ctx, 6)
            }
        }
        todaySolvedVal = UiHelpers.makeLabel(ctx, "0 / 2", sizeSp = 21f, bold = true, tabular = true)
        todaySolvedSub = UiHelpers.makeLabel(ctx, "0 / 10 this week", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        val todaySolvedTrack = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            weightSum = 1f
            layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, UiHelpers.dp(ctx, 6)).apply {
                topMargin = UiHelpers.dp(ctx, 8)
            }
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                setColor(UiHelpers.c(ctx, R.color.surface2))
            }
        }
        todaySolvedFill = View(ctx).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 0f)
            background = GradientDrawable().apply {
                cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                setColor(UiHelpers.c(ctx, R.color.copper))
            }
        }
        todaySolvedTrack.addView(todaySolvedFill)
        solvedCard.addView(makeKpiHeader(R.color.copper, "PROBLEMS SOLVED"))
        solvedCard.addView(UiHelpers.space(ctx, heightDp = 4))
        solvedCard.addView(todaySolvedVal)
        solvedCard.addView(todaySolvedSub)
        solvedCard.addView(todaySolvedTrack)

        kpiRow1.addView(studiedCard)
        kpiRow1.addView(solvedCard)

        val kpiRow2 = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            isBaselineAligned = false
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
        }
        val studyStreakCard = UiHelpers.makeCard(ctx, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 6)
            }
        }
        todayStudyStreakVal = UiHelpers.makeLabel(ctx, "0d", sizeSp = 19f, bold = true, tabular = true)
        todayStudyStreakSub = UiHelpers.makeLabel(ctx, "Best 0d", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        studyStreakCard.addView(makeKpiHeader(R.color.accent, "STUDY STREAK"))
        studyStreakCard.addView(UiHelpers.space(ctx, heightDp = 4))
        studyStreakCard.addView(todayStudyStreakVal)
        studyStreakCard.addView(todayStudyStreakSub)

        val solveStreakCard = UiHelpers.makeCard(ctx, padDp = 14).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1f).apply {
                marginStart = UiHelpers.dp(ctx, 6)
            }
        }
        todaySolveStreakVal = UiHelpers.makeLabel(ctx, "0d", sizeSp = 19f, bold = true, tabular = true)
        todaySolveStreakSub = UiHelpers.makeLabel(ctx, "0 pending", sizeSp = 11.5f, colorRes = R.color.ink_secondary, tabular = true).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
        }
        solveStreakCard.addView(makeKpiHeader(R.color.copper, "SOLVE STREAK"))
        solveStreakCard.addView(UiHelpers.space(ctx, heightDp = 4))
        solveStreakCard.addView(todaySolveStreakVal)
        solveStreakCard.addView(todaySolveStreakSub)

        kpiRow2.addView(studyStreakCard)
        kpiRow2.addView(solveStreakCard)

        val breakdownCard = UiHelpers.makeCard(ctx, padDp = 14)
        val bHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val bTitle = UiHelpers.makeLabel(ctx, "Today's Breakdown", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val logStudyBtn = UiHelpers.makeButton(
            ctx,
            "Log Study",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            callbacks.onRequestLogStudy()
        }
        bHdr.addView(bTitle)
        bHdr.addView(logStudyBtn)
        breakdownContainer = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
        breakdownCard.addView(bHdr)
        breakdownCard.addView(UiHelpers.space(ctx, heightDp = 10))
        breakdownCard.addView(breakdownContainer)

        val chartCard = UiHelpers.makeCard(ctx, padDp = 14)
        val chartHdr = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val chartTitle = UiHelpers.makeLabel(ctx, "Last 7 Days", sizeSp = 15f, bold = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        chartHdr.addView(chartTitle)
        chartHdr.addView(UiHelpers.makeDot(ctx, UiHelpers.c(ctx, R.color.copper), sizeDp = 8))
        chartHdr.addView(UiHelpers.makeLabel(ctx, " CF  ", sizeSp = 11f, colorRes = R.color.ink_secondary))
        chartHdr.addView(UiHelpers.makeDot(ctx, UiHelpers.c(ctx, R.color.accent), sizeDp = 8))
        chartHdr.addView(UiHelpers.makeLabel(ctx, " Study", sizeSp = 11f, colorRes = R.color.ink_secondary))

        sevenDayDetailText = UiHelpers.makeLabel(
            ctx,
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
            ).apply { topMargin = UiHelpers.dp(ctx, 4) }
        }

        sevenDayChart = SevenDayChartView(ctx).apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                UiHelpers.dp(ctx, 174),
            )
            onDaySelected = { day ->
                UiHelpers.hapticTick(this)
                if (day == null) {
                    sevenDayDetailText.text = "Tap any bar for details"
                    sevenDayDetailText.setTextColor(UiHelpers.c(ctx, R.color.ink_muted))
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
                    sevenDayDetailText.setTextColor(UiHelpers.c(ctx, R.color.ink_secondary))
                }
            }
        }
        chartCard.addView(chartHdr)
        chartCard.addView(sevenDayDetailText)
        chartCard.addView(UiHelpers.space(ctx, heightDp = 6))
        chartCard.addView(sevenDayChart)

        val sessionsCard = UiHelpers.makeCard(ctx, padDp = 14)
        sessionsCard.addView(UiHelpers.makeLabel(ctx, "Recent Sessions", sizeSp = 15f, bold = true))
        sessionsCard.addView(UiHelpers.space(ctx, heightDp = 10))
        sessionsContainer = LinearLayout(ctx).apply { orientation = LinearLayout.VERTICAL }
        sessionsCard.addView(sessionsContainer)

        col.addView(kpiRow1)
        col.addView(kpiRow2)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(breakdownCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(chartCard)
        col.addView(UiHelpers.space(ctx, heightDp = 12))
        col.addView(sessionsCard)
        addView(col)
    }

    override fun onDetachedFromWindow() {
        handler.removeCallbacks(clearDeleteConfirm)
        super.onDetachedFromWindow()
    }

    fun bind(stats: DashboardStats) {
        val ctx = context
        lastStats = stats

        todayStudiedVal.text = TimeFmt.formatDuration(stats.studiedTodayMin)
        val goalMin = stats.goalStudyMin.coerceAtLeast(15)
        val studyPct = ((stats.studiedTodayMin.toFloat() / goalMin.toFloat()) * 100f).toInt().coerceIn(0, 999)
        todayGoalSub.text = "Goal ${TimeFmt.formatDuration(goalMin)} ($studyPct%)"
        todayGoalSub.setTextColor(
            UiHelpers.c(ctx, if (stats.studiedTodayMin >= goalMin) R.color.green else R.color.ink_secondary),
        )
        val studyRatio = stats.studiedTodayMin.toFloat() / goalMin.toFloat()
        (todayGoalFill.layoutParams as LinearLayout.LayoutParams).weight =
            if (studyRatio > 0f) studyRatio.coerceIn(0.03f, 1f) else 0f
        todayGoalFill.requestLayout()

        todaySolvedVal.text = "${stats.solvedToday} / ${stats.goalDay}"
        todaySolvedSub.text = "${stats.solvedWeek} / ${stats.goalWeek} this week"
        todaySolvedSub.setTextColor(
            UiHelpers.c(ctx, if (stats.solvedToday >= stats.goalDay) R.color.green else R.color.ink_secondary),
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

        breakdownContainer.removeAllViews()
        if (stats.todayBreakdown.isEmpty()) {
            breakdownContainer.addView(
                UiHelpers.makeEmptyState(
                    ctx,
                    R.drawable.ic_nav_today,
                    "No study logged today",
                    "Start a focus timer or tap Log Study to record progress.",
                ),
            )
        } else {
            val maxMin = stats.todayBreakdown.maxOfOrNull { it.minutes }?.coerceAtLeast(1) ?: 1
            stats.todayBreakdown.forEach { cat ->
                val row = LinearLayout(ctx).apply {
                    orientation = LinearLayout.VERTICAL
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        ViewGroup.LayoutParams.WRAP_CONTENT,
                    ).apply { bottomMargin = UiHelpers.dp(ctx, 10) }
                }
                val top = LinearLayout(ctx).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                }
                val dot = UiHelpers.makeDot(ctx, parseHexColorOrDefault(cat.color), sizeDp = 8)
                val label = UiHelpers.makeLabel(ctx, cat.label, sizeSp = 13f, bold = true).apply {
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                        marginStart = UiHelpers.dp(ctx, 8)
                    }
                }
                val valTxt = UiHelpers.makeLabel(
                    ctx,
                    "${TimeFmt.formatDuration(cat.minutes)} (${cat.percent.toInt()}%)",
                    sizeSp = 12f,
                    colorRes = R.color.ink_secondary,
                    tabular = true,
                )
                top.addView(dot)
                top.addView(label)
                top.addView(valTxt)

                val track = LinearLayout(ctx).apply {
                    orientation = LinearLayout.HORIZONTAL
                    weightSum = 1f
                    layoutParams = LinearLayout.LayoutParams(
                        ViewGroup.LayoutParams.MATCH_PARENT,
                        UiHelpers.dp(ctx, 6),
                    ).apply { topMargin = UiHelpers.dp(ctx, 5) }
                    background = GradientDrawable().apply {
                        cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
                        setColor(UiHelpers.c(ctx, R.color.surface2))
                    }
                }
                val fill = View(ctx).apply {
                    val w = (cat.minutes.toFloat() / maxMin.toFloat()).coerceIn(0.04f, 1f)
                    layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, w)
                    background = GradientDrawable().apply {
                        cornerRadius = UiHelpers.dp(ctx, 99).toFloat()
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
        sevenDayDetailText.setTextColor(UiHelpers.c(ctx, R.color.ink_muted))

        renderRecentSessions(stats)
    }

    private fun renderRecentSessions(stats: DashboardStats) {
        val ctx = context
        sessionsContainer.removeAllViews()
        if (stats.recentSessions.isEmpty()) {
            sessionsContainer.addView(
                UiHelpers.makeEmptyState(
                    ctx,
                    R.drawable.ic_nav_queue,
                    "No recent sessions",
                    "Saved focus timers and manual study logs will appear here.",
                ),
            )
            return
        }
        stats.recentSessions.forEach { s ->
            val row = LinearLayout(ctx).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                val p = UiHelpers.dp(ctx, 11)
                setPadding(p, p, p, p)
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.MATCH_PARENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { bottomMargin = UiHelpers.dp(ctx, 8) }
                setBackgroundResource(R.drawable.bg_surface2)
            }
            val dot = UiHelpers.makeDot(ctx, parseHexColorOrDefault(s.color), sizeDp = 9)
            val info = LinearLayout(ctx).apply {
                orientation = LinearLayout.VERTICAL
                layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                    marginStart = UiHelpers.dp(ctx, 10)
                    marginEnd = UiHelpers.dp(ctx, 8)
                }
            }
            info.addView(
                UiHelpers.makeLabel(ctx, s.title, sizeSp = 13.5f, bold = true).apply {
                    maxLines = 1
                    ellipsize = TextUtils.TruncateAt.END
                },
            )
            val relDate = TimeFmt.formatRelativeDate(s.studyDate)
            info.addView(
                UiHelpers.makeLabel(
                    ctx,
                    "$relDate · ${s.category}",
                    sizeSp = 11.5f,
                    colorRes = R.color.ink_muted,
                ),
            )
            if (s.notes.isNotEmpty()) {
                info.addView(
                    UiHelpers.makeLabel(ctx, s.notes, sizeSp = 11.5f, colorRes = R.color.ink_secondary).apply {
                        maxLines = 2
                        ellipsize = TextUtils.TruncateAt.END
                        layoutParams = LinearLayout.LayoutParams(
                            ViewGroup.LayoutParams.MATCH_PARENT,
                            ViewGroup.LayoutParams.WRAP_CONTENT,
                        ).apply { topMargin = UiHelpers.dp(ctx, 2) }
                    },
                )
            }

            val dur = UiHelpers.makePill(
                ctx,
                TimeFmt.formatDuration(s.minutes),
                Color.argb(34, 56, 189, 248),
                UiHelpers.c(ctx, R.color.accent),
                hPadDp = 8,
                vPadDp = 3,
            ).apply {
                fontFeatureSettings = "tnum"
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(ctx, 8) }
            }

            val confirming = pendingDeleteSessionId == s.clientId
            val delView: View = if (confirming) {
                UiHelpers.makeButton(ctx, "Confirm", R.drawable.bg_btn_danger, compact = true) {
                    handler.removeCallbacks(clearDeleteConfirm)
                    pendingDeleteSessionId = null
                    callbacks.onDeleteSession(s.clientId)
                }.apply {
                    minimumHeight = UiHelpers.dp(ctx, 32)
                    setPadding(UiHelpers.dp(ctx, 10), UiHelpers.dp(ctx, 5), UiHelpers.dp(ctx, 10), UiHelpers.dp(ctx, 5))
                    textSize = 11.5f
                }
            } else {
                UiHelpers.makeIconButton(
                    ctx,
                    R.drawable.ic_close,
                    "Delete session",
                    bgRes = R.drawable.bg_btn_secondary,
                    iconSizeDp = 15,
                    tintColorRes = R.color.ink_muted,
                    sizeDp = 32,
                ) {
                    UiHelpers.hapticTick(sessionsContainer)
                    pendingDeleteSessionId = s.clientId
                    handler.removeCallbacks(clearDeleteConfirm)
                    handler.postDelayed(clearDeleteConfirm, 3000L)
                    renderRecentSessions(stats)
                }
            }
            row.addView(dot)
            row.addView(info)
            row.addView(dur)
            row.addView(delView)
            sessionsContainer.addView(row)
        }
    }

    private fun makeKpiHeader(dotColorRes: Int, title: String): LinearLayout = LinearLayout(context).apply {
        orientation = LinearLayout.HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        addView(UiHelpers.makeDot(context, UiHelpers.c(context, dotColorRes), sizeDp = 7))
        addView(
            UiHelpers.makeLabel(context, title, sizeSp = 10.5f, colorRes = R.color.ink_muted, bold = true).apply {
                letterSpacing = 0.04f
                layoutParams = LinearLayout.LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginStart = UiHelpers.dp(context, 6) }
            },
        )
    }
}
