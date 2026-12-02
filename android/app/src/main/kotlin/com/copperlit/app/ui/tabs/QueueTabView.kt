package com.copperlit.app.ui.tabs

import android.content.Context
import android.graphics.drawable.GradientDrawable
import android.text.Editable
import android.text.TextWatcher
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.TextView
import androidx.recyclerview.widget.LinearLayoutManager
import androidx.recyclerview.widget.RecyclerView
import com.copperlit.app.R
import com.copperlit.app.model.*
import com.copperlit.app.ui.common.UiHelpers
import com.copperlit.app.ui.widgets.ProblemAdapter
import java.time.LocalDate

/**
 * Codeforces problem queue screen: quick handle setup, search, filter chips, sort menu, and problem list.
 */
class QueueTabView(
    context: Context,
    private val callbacks: Callbacks,
) : LinearLayout(context) {

    enum class Filter { PENDING, DUE, SOLVED, ALL }

    interface Callbacks {
        fun onQuickSetupHandle(handle: String)
        fun onSyncCodeforces()
        fun onAddProblem()
        fun onReplanDeadlines()
        fun onOpenProblemDetail(problem: Problem)
        fun onUpdateProblemStatus(problemKey: String, newStatus: String)
        fun onStartProblemTimer(problem: Problem)
        fun onOpenProblemBrowser(problem: Problem)
        fun onSortChanged(sort: String)
    }

    var currentSort: String = SORT_PRIORITY
        private set

    private var queueFilter = Filter.PENDING
    private var queueQuery = ""
    private var lastProblems: List<Problem> = emptyList()
    private var lastActiveKey = ""
    private var lastActiveRunning = false

    private val queueQuickSetupCard: LinearLayout
    private val queueQuickHandleInput: EditText
    private val queueSyncCfBtn: TextView
    private val queueSearchClearBtn: ImageView
    private val queueCountBadge: TextView
    private val queueSortBtn: TextView
    private val queueFilterBtns = HashMap<Filter, TextView>()
    private val queueRecycler: RecyclerView
    private val queueEmptyContainer: LinearLayout
    private val problemAdapter: ProblemAdapter

    init {
        val ctx = context
        orientation = VERTICAL
        val p = UiHelpers.dp(ctx, 14)
        setPadding(p, p, p, 0)

        queueQuickSetupCard = UiHelpers.makeCard(ctx, padDp = 12).apply {
            visibility = View.GONE
            layoutParams = LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(ctx, 10) }
        }
        queueQuickHandleInput = UiHelpers.makeInput(ctx, "Codeforces handle (e.g. tourist)")
        val quickFetchRow = LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 8) }
        }
        queueQuickHandleInput.layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.4f).apply {
            marginEnd = UiHelpers.dp(ctx, 8)
        }
        val fetchBtn = UiHelpers.makeButton(
            ctx,
            "Fetch",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 14,
        ) {
            val h = queueQuickHandleInput.text.toString().trim()
            if (h.isEmpty()) {
                UiHelpers.toast(ctx, "Enter your Codeforces handle")
            } else {
                callbacks.onQuickSetupHandle(h)
            }
        }.apply { layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f) }
        quickFetchRow.addView(queueQuickHandleInput)
        quickFetchRow.addView(fetchBtn)
        queueQuickSetupCard.addView(UiHelpers.makeLabel(ctx, "Standalone Codeforces Setup", sizeSp = 14f, bold = true))
        queueQuickSetupCard.addView(
            UiHelpers.makeLabel(
                ctx,
                "Enter your handle to sync problems & deadlines directly on your phone (or configure full filters in Settings).",
                sizeSp = 12f,
                colorRes = R.color.ink_secondary,
            ),
        )
        queueQuickSetupCard.addView(quickFetchRow)

        val actionsRow = LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            layoutParams = LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { bottomMargin = UiHelpers.dp(ctx, 10) }
        }
        queueSyncCfBtn = UiHelpers.makeButton(
            ctx,
            "Sync CF",
            R.drawable.bg_btn_primary,
            compact = true,
            iconRes = R.drawable.ic_sync,
            iconSizeDp = 15,
        ) {
            callbacks.onSyncCodeforces()
        }.apply {
            layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1.2f).apply {
                marginEnd = UiHelpers.dp(ctx, 7)
            }
        }
        val addProbBtn = UiHelpers.makeButton(
            ctx,
            "Add",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_add,
            iconSizeDp = 15,
        ) {
            callbacks.onAddProblem()
        }.apply {
            layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.9f).apply {
                marginEnd = UiHelpers.dp(ctx, 7)
            }
        }
        val replanBtn = UiHelpers.makeButton(
            ctx,
            "Replan",
            R.drawable.bg_btn_secondary,
            compact = true,
            iconRes = R.drawable.ic_calendar,
            iconSizeDp = 14,
        ) {
            callbacks.onReplanDeadlines()
        }.apply {
            layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 0.95f)
        }
        actionsRow.addView(queueSyncCfBtn)
        actionsRow.addView(addProbBtn)
        actionsRow.addView(replanBtn)

        val searchBoxDrawable = GradientDrawable().apply {
            cornerRadius = UiHelpers.dp(ctx, 11).toFloat()
            setColor(UiHelpers.c(ctx, R.color.surface2))
            setStroke(UiHelpers.dp(ctx, 1), UiHelpers.c(ctx, R.color.border))
        }
        val queueSearchBox = LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            background = searchBoxDrawable
            setPadding(UiHelpers.dp(ctx, 11), 0, UiHelpers.dp(ctx, 6), 0)
            minimumHeight = UiHelpers.dp(ctx, 44)
        }
        val searchIcon = UiHelpers.makeIcon(
            ctx,
            R.drawable.ic_search,
            sizeDp = 18,
            tintColor = UiHelpers.c(ctx, R.color.ink_muted),
        )
        val searchInput = EditText(ctx).apply {
            hint = "Search key, problem, contest..."
            isSingleLine = true
            imeOptions = EditorInfo.IME_ACTION_SEARCH
            textSize = 14f
            setTextColor(UiHelpers.c(ctx, R.color.ink))
            setHintTextColor(UiHelpers.c(ctx, R.color.ink_muted))
            background = null
            setPadding(UiHelpers.dp(ctx, 8), UiHelpers.dp(ctx, 10), UiHelpers.dp(ctx, 6), UiHelpers.dp(ctx, 10))
            layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
            setOnFocusChangeListener { _, hasFocus ->
                searchBoxDrawable.setStroke(
                    UiHelpers.dp(ctx, if (hasFocus) 2 else 1),
                    UiHelpers.c(ctx, if (hasFocus) R.color.accent else R.color.border),
                )
            }
        }
        queueSearchClearBtn = UiHelpers.makeIconButton(
            ctx,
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
                applyFilterAndRender()
            }
        })
        queueSearchBox.addView(searchIcon)
        queueSearchBox.addView(searchInput)
        queueSearchBox.addView(queueSearchClearBtn)

        val filterChipsRow = LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
        }
        val filterScroll = HorizontalScrollView(ctx).apply {
            isHorizontalScrollBarEnabled = false
            layoutParams = LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply { topMargin = UiHelpers.dp(ctx, 10) }
            addView(filterChipsRow)
        }
        listOf(
            Filter.PENDING to "Pending",
            Filter.DUE to "Due",
            Filter.SOLVED to "Solved",
            Filter.ALL to "All",
        ).forEach { (flt, title) ->
            val btn = UiHelpers.makeButton(ctx, title, R.drawable.bg_btn_secondary, compact = true) {
                UiHelpers.hapticTick(filterChipsRow)
                queueFilter = flt
                applyFilterAndRender()
            }.apply {
                layoutParams = LayoutParams(
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                    ViewGroup.LayoutParams.WRAP_CONTENT,
                ).apply { marginEnd = UiHelpers.dp(ctx, 6) }
            }
            queueFilterBtns[flt] = btn
            filterChipsRow.addView(btn)
        }

        val metaSortBar = LinearLayout(ctx).apply {
            orientation = HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            layoutParams = LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT,
            ).apply {
                topMargin = UiHelpers.dp(ctx, 8)
                bottomMargin = UiHelpers.dp(ctx, 8)
            }
        }
        queueCountBadge = UiHelpers.makeLabel(ctx, "0 problems", sizeSp = 12f, colorRes = R.color.ink_secondary, tabular = true).apply {
            layoutParams = LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
        }
        queueSortBtn = UiHelpers.makeButton(ctx, sortLabel(currentSort), R.drawable.bg_btn_secondary, compact = true) {
            showSortPopup()
        }.apply {
            UiHelpers.setTrailingIcon(this, R.drawable.ic_chevron_down, sizeDp = 16, tintColor = UiHelpers.c(ctx, R.color.ink_secondary), padDp = 4)
        }
        metaSortBar.addView(queueCountBadge)
        metaSortBar.addView(queueSortBtn)

        problemAdapter = ProblemAdapter(
            onOpenDetail = { prob -> callbacks.onOpenProblemDetail(prob) },
            onCycleStatus = { prob, anchor -> showStatusPopup(prob, anchor) },
            onStartTimer = { prob -> callbacks.onStartProblemTimer(prob) },
            onOpenBrowser = { prob -> callbacks.onOpenProblemBrowser(prob) },
        )
        queueRecycler = RecyclerView(ctx).apply {
            layoutManager = LinearLayoutManager(ctx)
            adapter = problemAdapter
            clipToPadding = false
            setPadding(0, 0, 0, UiHelpers.dp(ctx, 16))
            layoutParams = LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }
        queueEmptyContainer = UiHelpers.makeEmptyState(
            ctx,
            R.drawable.ic_nav_queue,
            "No matching problems",
            "Tap Sync CF or Add, or connect Google Drive in Settings.",
        ).apply {
            visibility = View.GONE
            layoutParams = LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 0, 1f)
        }

        addView(queueQuickSetupCard)
        addView(actionsRow)
        addView(queueSearchBox)
        addView(filterScroll)
        addView(metaSortBar)
        addView(queueEmptyContainer)
        addView(queueRecycler)
    }

    fun bind(
        allProblems: List<Problem>,
        handleConfigured: Boolean,
        cfSyncBusy: Boolean,
        activeKind: String,
        activeKey: String,
        activeRunning: Boolean,
    ): Pair<Int, Int> {
        lastProblems = allProblems
        lastActiveKey = if (activeKind == KIND_PROBLEM) activeKey else ""
        lastActiveRunning = activeRunning

        queueQuickSetupCard.visibility = if (!handleConfigured) View.VISIBLE else View.GONE
        queueSyncCfBtn.isEnabled = !cfSyncBusy
        UiHelpers.setButtonContent(
            queueSyncCfBtn,
            if (cfSyncBusy) "Syncing…" else "Sync CF",
            R.drawable.ic_sync,
            iconSizeDp = 15,
            tintColor = UiHelpers.c(context, R.color.ink),
        )

        return applyFilterAndRender()
    }

    fun setActiveTimerTarget(kind: String, key: String, running: Boolean) {
        val probKey = if (kind == KIND_PROBLEM) key else ""
        lastActiveKey = probKey
        lastActiveRunning = running
        problemAdapter.setActiveTimerTarget(probKey, running)
    }

    private fun applyFilterAndRender(): Pair<Int, Int> {
        val all = lastProblems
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

        queueFilterBtns[Filter.PENDING]?.text = "Pending · $pendingCount"
        queueFilterBtns[Filter.DUE]?.text = "Due · $dueCount"
        queueFilterBtns[Filter.SOLVED]?.text = "Solved · $solvedCount"
        queueFilterBtns[Filter.ALL]?.text = "All · ${all.size}"
        queueFilterBtns.forEach { (flt, btn) -> UiHelpers.styleChip(context, btn, flt == queueFilter) }

        queueSortBtn.text = sortLabel(currentSort)
        UiHelpers.setTrailingIcon(
            queueSortBtn,
            R.drawable.ic_chevron_down,
            sizeDp = 16,
            tintColor = UiHelpers.c(context, R.color.ink_secondary),
            padDp = 4,
        )

        val q = queueQuery.lowercase()
        val filtered = all.filter { p ->
            val isPending = p.status == STATUS_TODO || p.status == STATUS_DOING
            val matchesTab = when (queueFilter) {
                Filter.PENDING -> isPending
                Filter.DUE -> isPending && p.deadline.isNotEmpty() && p.deadline <= todayStr
                Filter.SOLVED -> p.status == STATUS_SOLVED
                Filter.ALL -> true
            }
            val matchesQuery = q.isEmpty() ||
                p.key.lowercase().contains(q) ||
                p.index.lowercase().contains(q) ||
                p.name.lowercase().contains(q) ||
                p.contestName.lowercase().contains(q)
            matchesTab && matchesQuery
        }
        problemAdapter.setActiveTimerTarget(lastActiveKey, lastActiveRunning)
        problemAdapter.submitList(filtered)

        val unit = if (filtered.size == 1) "problem" else "problems"
        queueCountBadge.text = if (q.isNotEmpty()) "${filtered.size} matching" else "${filtered.size} $unit"
        val isEmpty = filtered.isEmpty()
        queueEmptyContainer.visibility = if (isEmpty) View.VISIBLE else View.GONE
        queueRecycler.visibility = if (isEmpty) View.GONE else View.VISIBLE

        return dueCount to overdueCount
    }

    private fun showStatusPopup(problem: Problem, anchor: View) {
        val menu = PopupMenu(context, anchor)
        val statuses = listOf(STATUS_TODO, STATUS_DOING, STATUS_SOLVED, STATUS_SKIPPED)
        statuses.forEachIndexed { i, s ->
            val title = if (s == problem.status) "✓ $s" else s
            menu.menu.add(0, i, i, title)
        }
        menu.setOnMenuItemClickListener { item ->
            callbacks.onUpdateProblemStatus(problem.key, statuses[item.itemId])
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
        val menu = PopupMenu(context, queueSortBtn)
        opts.forEachIndexed { i, (key, label) ->
            menu.menu.add(0, i, i, if (key == currentSort) "✓ $label" else label)
        }
        menu.setOnMenuItemClickListener { item ->
            currentSort = opts[item.itemId].first
            callbacks.onSortChanged(currentSort)
            true
        }
        menu.show()
    }
}
