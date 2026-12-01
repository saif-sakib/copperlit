package com.copperlit.app.cf

import com.copperlit.app.model.*
import java.nio.charset.StandardCharsets
import java.time.LocalDate
import java.time.temporal.ChronoUnit

/**
 * Deterministic upsolve deadline planner and sorter matching desktop/internal/planner/planner.go.
 */
object ProblemPlanner {

    enum class ScheduleMode {
        NEW,
        ALL,
        REFILL,
    }

    /**
     * FNV-1a + Murmur3 finalizer avalanche identical to Go planner.ShuffleValue.
     */
    fun shuffleValue(text: String): Double {
        var h: UInt = 0x811c9dc5u
        for (b in text.toByteArray(StandardCharsets.UTF_8)) {
            h = h xor (b.toUInt() and 0xFFu)
            h *= 0x01000193u
        }
        h = h xor (h shr 15)
        h *= 0x85ebca6bu
        h = h xor (h shr 13)
        h *= 0xc2b2ae35u
        h = h xor (h shr 16)
        return h.toDouble() / 4294967296.0
    }

    fun planRank(order: String, seed: String, rating: Int, key: String): Double = when (order) {
        PLAN_ORDER_RANDOM -> shuffleValue("$seed|$key")
        PLAN_ORDER_HARD -> (9999 - rating).toDouble() / 10000.0
        else -> if (rating <= 0) 0.9999 else rating.toDouble() / 10000.0
    }

    private fun effectiveRating(r: Int): Int = if (r <= 0) 99999 else r

    private fun parseLocalDate(s: String): LocalDate? {
        val clean = s.trim()
        if (clean.isEmpty()) return null
        return try {
            LocalDate.parse(clean)
        } catch (_: Exception) {
            null
        }
    }

    fun planDeadlines(
        problems: List<Problem>,
        settings: SyncSettings,
        seed: String,
        modeIn: ScheduleMode,
        today: LocalDate = LocalDate.now(),
    ): Map<String, String> {
        val perDay = settings.goalDay.coerceAtLeast(1)
        val firstDay = today.plusDays(1).toString()
        val mode = if (
            modeIn == ScheduleMode.REFILL &&
            problems.any { it.deadline == firstDay && (it.status == STATUS_TODO || it.status == STATUS_DOING) }
        ) {
            ScheduleMode.NEW
        } else {
            modeIn
        }

        val used = HashMap<Long, Int>()
        data class QueueItem(
            val key: String,
            val doing: Boolean,
            val contestDate: String,
            val rating: Int,
            val rank: Double,
        )

        val queue = ArrayList<QueueItem>()
        for (p in problems) {
            if (p.key.isEmpty()) continue
            if (p.status != STATUS_TODO && p.status != STATUS_DOING) continue

            val canMove = mode == ScheduleMode.ALL ||
                (mode == ScheduleMode.REFILL && p.deadlineAuto && p.deadline > firstDay)
            if (!canMove) {
                val due = parseLocalDate(p.deadline)
                if (due != null) {
                    val off = ChronoUnit.DAYS.between(today, due)
                    if (off >= 1L) {
                        used[off] = (used[off] ?: 0) + 1
                    }
                    continue
                }
            }
            queue.add(
                QueueItem(
                    key = p.key,
                    doing = p.status == STATUS_DOING,
                    contestDate = p.contestDate,
                    rating = p.rating,
                    rank = planRank(settings.planOrder, seed, p.rating, p.key),
                ),
            )
        }

        if (queue.isEmpty()) return emptyMap()

        queue.sortWith { a, b ->
            when {
                a.doing != b.doing -> if (a.doing) -1 else 1
                settings.planOrder != PLAN_ORDER_NEWEST && a.rank != b.rank -> a.rank.compareTo(b.rank)
                a.contestDate != b.contestDate -> b.contestDate.compareTo(a.contestDate)
                a.rating != b.rating -> effectiveRating(a.rating).compareTo(effectiveRating(b.rating))
                else -> a.key.compareTo(b.key)
            }
        }

        val updates = LinkedHashMap<String, String>(queue.size)
        var offset = 1L
        for (item in queue) {
            while ((used[offset] ?: 0) >= perDay) {
                offset++
            }
            used[offset] = (used[offset] ?: 0) + 1
            updates[item.key] = today.plusDays(offset).toString()
        }
        return updates
    }

    fun priorityScore(p: Problem, planOrder: String, seed: String): Double {
        val rank = when (p.status) {
            STATUS_DOING -> 0
            STATUS_TODO -> 1
            STATUS_SKIPPED -> 2
            STATUS_SOLVED -> 3
            else -> 1
        }
        val base = rank.toDouble() * 1_000_000.0
        val parsed = parseLocalDate(p.deadline)
        val dayNum = parsed?.toEpochDay()?.toDouble() ?: 999_999.0
        return base + dayNum + planRank(planOrder, seed, p.rating, p.key)
    }

    private fun sortableDeadline(d: String): String = d.ifEmpty { "9999-99-99" }

    fun sortProblems(
        problems: List<Problem>,
        sortBy: String,
        planOrder: String,
        seed: String,
    ): List<Problem> = when (sortBy) {
        SORT_DEADLINE -> problems.sortedWith(
            compareBy<Problem> { sortableDeadline(it.deadline) }
                .thenBy { effectiveRating(it.rating) }
                .thenBy { it.key },
        )
        SORT_RATING_ASC -> problems.sortedWith(
            compareBy<Problem> { effectiveRating(it.rating) }
                .thenBy { sortableDeadline(it.deadline) }
                .thenBy { it.key },
        )
        SORT_RATING_DESC -> problems.sortedWith(
            compareByDescending<Problem> { it.rating }
                .thenBy { sortableDeadline(it.deadline) }
                .thenBy { it.key },
        )
        SORT_NEWEST -> problems.sortedWith(
            compareByDescending<Problem> { it.contestDate }
                .thenByDescending { it.contestId }
                .thenBy { it.index },
        )
        else -> problems.sortedWith(
            compareBy<Problem> { priorityScore(it, planOrder, seed) }
                .thenBy { it.key },
        )
    }
}
