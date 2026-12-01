package com.copperlit.app.ui

import android.graphics.Color
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.TextView
import androidx.recyclerview.widget.DiffUtil
import androidx.recyclerview.widget.ListAdapter
import androidx.recyclerview.widget.RecyclerView
import com.copperlit.app.R
import com.copperlit.app.model.*
import java.time.LocalDate

class ProblemAdapter(
    private val onOpenDetail: (Problem) -> Unit,
    private val onCycleStatus: (Problem, View) -> Unit,
    private val onStartTimer: (Problem) -> Unit,
    private val onOpenBrowser: (Problem) -> Unit,
) : ListAdapter<Problem, ProblemAdapter.VH>(DIFF) {

    class VH(
        val root: LinearLayout,
        val ratingBadge: TextView,
        val titleText: TextView,
        val statusBadge: TextView,
        val metaText: TextView,
        val openBtn: TextView,
        val startBtn: TextView,
    ) : RecyclerView.ViewHolder(root)

    override fun onCreateViewHolder(parent: ViewGroup, viewType: Int): VH {
        val ctx = parent.context
        val card = UiHelpers.makeCard(ctx, padDp = 12).apply {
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
        )
        val titleText = UiHelpers.makeLabel(ctx, "", sizeSp = 14.5f, bold = true).apply {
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
        )
        topRow.addView(ratingBadge)
        topRow.addView(titleText)
        topRow.addView(statusBadge)

        val bottomRow = LinearLayout(ctx).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(ctx, 8)
            }
        }
        val metaText = UiHelpers.makeLabel(ctx, "", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true).apply {
            layoutParams = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        val openBtn = UiHelpers.makeButton(ctx, "↗", R.drawable.bg_btn_secondary, compact = true) {}
        val startBtn = UiHelpers.makeButton(ctx, "▶ Timer", R.drawable.bg_btn_primary, compact = true) {}.apply {
            layoutParams = LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                marginStart = UiHelpers.dp(ctx, 8)
            }
        }
        bottomRow.addView(metaText)
        bottomRow.addView(openBtn)
        bottomRow.addView(startBtn)

        card.addView(topRow)
        card.addView(bottomRow)
        return VH(card, ratingBadge, titleText, statusBadge, metaText, openBtn, startBtn)
    }

    override fun onBindViewHolder(holder: VH, position: Int) {
        val p = getItem(position)
        val ctx = holder.root.context

        val ratingStr = if (p.rating > 0) "${p.rating}" else "—"
        val rColor = ratingColorInt(p.rating)
        val rBg = Color.argb(38, Color.red(rColor), Color.green(rColor), Color.blue(rColor))
        holder.ratingBadge.text = "${p.index.ifEmpty { "?" }} · $ratingStr"
        holder.ratingBadge.setTextColor(rColor)
        (holder.ratingBadge.background as? android.graphics.drawable.GradientDrawable)?.setColor(rBg)

        holder.titleText.text = p.name.ifEmpty { p.key }

        val (stBg, stFg) = UiHelpers.statusBadgeColors(ctx, p.status)
        holder.statusBadge.text = p.status
        holder.statusBadge.setTextColor(stFg)
        (holder.statusBadge.background as? android.graphics.drawable.GradientDrawable)?.setColor(stBg)
        holder.statusBadge.setOnClickListener { view -> onCycleStatus(p, view) }

        val todayStr = LocalDate.now().toString()
        val isPending = p.status == STATUS_TODO || p.status == STATUS_DOING
        val metaParts = ArrayList<String>()
        if (p.contestName.isNotEmpty()) metaParts.add(p.contestName)
        if (p.deadline.isNotEmpty()) {
            val tag = when {
                isPending && p.deadline < todayStr -> "Overdue ${TimeFmt.formatDueShort(p.deadline)}"
                isPending && p.deadline == todayStr -> "Due Today"
                else -> "Due ${TimeFmt.formatDueShort(p.deadline)}"
            }
            metaParts.add(tag)
        }
        if (p.timeMinutes > 0) metaParts.add(TimeFmt.formatDuration(p.timeMinutes))
        if (p.notes.isNotEmpty()) metaParts.add("Note")
        holder.metaText.text = metaParts.joinToString(" · ").ifEmpty { "Codeforces" }
        holder.metaText.setTextColor(
            UiHelpers.c(
                ctx,
                when {
                    isPending && p.deadline.isNotEmpty() && p.deadline < todayStr -> R.color.red
                    isPending && p.deadline == todayStr -> R.color.copper
                    else -> R.color.ink_secondary
                },
            ),
        )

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
