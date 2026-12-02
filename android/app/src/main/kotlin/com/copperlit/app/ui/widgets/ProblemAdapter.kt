package com.copperlit.app.ui.widgets

import android.graphics.Color
import android.text.TextUtils
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import com.copperlit.app.R
import com.copperlit.app.model.*
import com.copperlit.app.ui.common.UiHelpers
import java.time.LocalDate

class ProblemAdapter(
    private val onOpenDetail: (Problem) -> Unit,
    private val onCycleStatus: (Problem, View) -> Unit,
    private val onStartTimer: (Problem) -> Unit,
    private val onOpenBrowser: (Problem) -> Unit,
) : ListAdapter<Problem, ProblemAdapter.VH>(DIFF) {

    private var activeProblemKey: String = ""
    private var activeTimerRunning: Boolean = false

    fun setActiveTimerTarget(problemKey: String, running: Boolean) {
        if (activeProblemKey == problemKey && activeTimerRunning == running) return
        val prevKey = activeProblemKey
        activeProblemKey = problemKey
        activeTimerRunning = running
        currentList.forEachIndexed { index, problem ->
            if (problem.key == prevKey || problem.key == problemKey) {
                notifyItemChanged(index)
            }
        }
    }

    class VH(
        val root: LinearLayout,
        val ratingBadge: TextView,
        val titleText: TextView,
        val statusBadge: TextView,
        val contestText: TextView,
        val duePill: TextView,
        val durationPill: TextView,
        val notePill: TextView,
        val openBtn: ImageView,
        val startBtn: TextView,
    ) : RecyclerView.ViewHolder(root)

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
        val ctx = parent.context
        val card = LinearLayout(ctx).apply {
            orientation = LinearLayout.VERTICAL
            val p = UiHelpers.dp(ctx, 13)
            setPadding(p, p, p, p)
            isClickable = true
            isFocusable = true
            background = UiHelpers.makeRippleBg(
                fillColor = UiHelpers.c(ctx, R.color.surface),
                cornerRadiusPx = UiHelpers.dp(ctx, 15).toFloat(),
                strokeColor = UiHelpers.c(ctx, R.color.border),
                strokeWidthPx = UiHelpers.dp(ctx, 1),
            )
            layoutParams = RecyclerView.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                bottomMargin = UiHelpers.dp(ctx, 10)
            }
        }

        val topRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val ratingBadge = UiHelpers.makePill(
            ctx,
            "CF",
            Color.argb(40, 139, 148, 158),
            UiHelpers.c(ctx, R.color.ink_secondary),
            hPadDp = 8,
            vPadDp = 3,
        ).apply { fontFeatureSettings = "tnum" }
        val titleText = UiHelpers.makeLabel(ctx, "", sizeSp = 14.5f, bold = true).apply {
            maxLines = 2
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginStart = UiHelpers.dp(ctx, 8)
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        val statusBadge = UiHelpers.makePill(
            ctx,
            STATUS_TODO,
            Color.argb(40, 245, 158, 11),
            UiHelpers.c(ctx, R.color.copper),
            hPadDp = 9,
            vPadDp = 4,
            ripple = true,
        )
        topRow.addView(ratingBadge)
        topRow.addView(titleText)
        topRow.addView(statusBadge)

        val contestText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_secondary).apply {
            maxLines = 1
            ellipsize = TextUtils.TruncateAt.END
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 5) }
        }

        val bottomRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(ctx, 9)
            }
        }

        val badgesRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f).apply {
                marginEnd = UiHelpers.dp(ctx, 8)
            }
        }
        val duePill = UiHelpers.makePill(
            ctx,
            "",
            UiHelpers.c(ctx, R.color.surface2),
            UiHelpers.c(ctx, R.color.ink_secondary),
            hPadDp = 7,
            vPadDp = 2,
        ).apply {
            textSize = 10.5f
            fontFeatureSettings = "tnum"
            maxLines = 1
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(ctx, 5) }
        }
        val durationPill = UiHelpers.makePill(
            ctx,
            "",
            UiHelpers.c(ctx, R.color.surface2),
            UiHelpers.c(ctx, R.color.accent),
            hPadDp = 7,
            vPadDp = 2,
        ).apply {
            textSize = 10.5f
            fontFeatureSettings = "tnum"
            maxLines = 1
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { marginEnd = UiHelpers.dp(ctx, 5) }
        }
        val notePill = UiHelpers.makePill(
            ctx,
            "Note",
            UiHelpers.c(ctx, R.color.surface2),
            UiHelpers.c(ctx, R.color.ink_muted),
            hPadDp = 7,
            vPadDp = 2,
        ).apply {
            textSize = 10.5f
            maxLines = 1
        }
        badgesRow.addView(duePill)
        badgesRow.addView(durationPill)
        badgesRow.addView(notePill)

        val openBtn = UiHelpers.makeIconButton(
            ctx,
            R.drawable.ic_open_external,
            "Open in Codeforces",
            bgRes = R.drawable.bg_btn_secondary,
            iconSizeDp = 16,
            tintColorRes = R.color.ink_secondary,
            sizeDp = 34,
        ) {}
        val startBtn = UiHelpers.makeButton(
            ctx,
            "Timer",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_play,
            iconSizeDp = 14,
        ) {}.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginStart = UiHelpers.dp(ctx, 7)
            }
        }
        bottomRow.addView(badgesRow)
        bottomRow.addView(openBtn)
        bottomRow.addView(startBtn)

        card.addView(topRow)
        card.addView(contestText)
        card.addView(bottomRow)
        return VH(card, ratingBadge, titleText, statusBadge, contestText, duePill, durationPill, notePill, openBtn, startBtn)
    }

    override fun onBindViewHolder(holder: VH, position: Int) {
        val p = getItem(position)
        val ctx = holder.root.context
        val isActiveTarget = p.key == activeProblemKey

        UiHelpers.unwrapGradient(holder.root.background)?.apply {
            setColor(
                if (isActiveTarget) UiHelpers.c(ctx, R.color.surface_elevated)
                else UiHelpers.c(ctx, R.color.surface),
            )
            setStroke(
                UiHelpers.dp(ctx, if (isActiveTarget) 2 else 1),
                UiHelpers.c(ctx, if (isActiveTarget) R.color.accent else R.color.border),
            )
        }

        val ratingStr = if (p.rating > 0) "${p.rating}" else "—"
        val rColor = ratingColorInt(p.rating)
        val rBg = Color.argb(38, Color.red(rColor), Color.green(rColor), Color.blue(rColor))
        holder.ratingBadge.text = "${p.index.ifEmpty { "?" }} · $ratingStr"
        holder.ratingBadge.setTextColor(rColor)
        UiHelpers.updatePillBg(holder.ratingBadge, rBg)

        holder.titleText.text = p.name.ifEmpty { p.key }

        val (stBg, stFg) = UiHelpers.statusBadgeColors(ctx, p.status)
        holder.statusBadge.text = p.status
        holder.statusBadge.setTextColor(stFg)
        UiHelpers.updatePillBg(holder.statusBadge, stBg)
        holder.statusBadge.setOnClickListener { view -> onCycleStatus(p, view) }

        holder.contestText.text = p.contestName.ifEmpty { "Codeforces ${p.key}" }

        val todayStr = LocalDate.now().toString()
        val isPending = p.status == STATUS_TODO || p.status == STATUS_DOING
        if (p.deadline.isNotEmpty()) {
            holder.duePill.visibility = View.VISIBLE
            val (dueText, dueBg, dueFg) = when {
                isPending && p.deadline < todayStr -> Triple(
                    "Overdue ${TimeFmt.formatDueShort(p.deadline)}",
                    Color.argb(40, 239, 68, 68),
                    UiHelpers.c(ctx, R.color.red),
                )
                isPending && p.deadline == todayStr -> Triple(
                    "Due Today",
                    Color.argb(40, 245, 158, 11),
                    UiHelpers.c(ctx, R.color.copper),
                )
                else -> Triple(
                    "Due ${TimeFmt.formatDueShort(p.deadline)}",
                    UiHelpers.c(ctx, R.color.surface2),
                    UiHelpers.c(ctx, R.color.ink_secondary),
                )
            }
            holder.duePill.text = dueText
            holder.duePill.setTextColor(dueFg)
            UiHelpers.updatePillBg(holder.duePill, dueBg)
        } else {
            holder.duePill.visibility = View.GONE
        }

        if (p.timeMinutes > 0) {
            holder.durationPill.visibility = View.VISIBLE
            holder.durationPill.text = TimeFmt.formatDuration(p.timeMinutes)
        } else {
            holder.durationPill.visibility = View.GONE
        }

        holder.notePill.visibility = if (p.notes.isNotEmpty()) View.VISIBLE else View.GONE

        if (isActiveTarget) {
            if (activeTimerRunning) {
                holder.startBtn.setBackgroundResource(R.drawable.bg_btn_success)
                UiHelpers.setButtonContent(
                    holder.startBtn,
                    "Focusing",
                    R.drawable.ic_play,
                    iconSizeDp = 14,
                    tintColor = UiHelpers.c(ctx, R.color.ink),
                )
            } else {
                holder.startBtn.setBackgroundResource(R.drawable.bg_btn_amber)
                UiHelpers.setButtonContent(
                    holder.startBtn,
                    "Active",
                    R.drawable.ic_play,
                    iconSizeDp = 14,
                    tintColor = UiHelpers.c(ctx, R.color.ink),
                )
            }
        } else {
            holder.startBtn.setBackgroundResource(R.drawable.bg_btn_primary)
            UiHelpers.setButtonContent(
                holder.startBtn,
                "Timer",
                R.drawable.ic_play,
                iconSizeDp = 14,
                tintColor = UiHelpers.c(ctx, R.color.ink),
            )
        }

        holder.root.setOnClickListener { onOpenDetail(p) }
        holder.openBtn.setOnClickListener { onOpenBrowser(p) }
        holder.startBtn.setOnClickListener { onStartTimer(p) }
    }

    companion object {
        private val DIFF = object : DiffUtil.ItemCallback<Problem>() {
            override fun areItemsTheSame(oldItem: Problem, newItem: Problem): Boolean = oldItem.key == newItem.key
            override fun areContentsTheSame(oldItem: Problem, newItem: Problem): Boolean = oldItem == newItem
        }
    }
}
