package com.copperlit.app.timer

internal data class PillBounds(val left: Int, val top: Int, val right: Int, val bottom: Int) {
    val width: Int get() = right - left
}

internal data class PillDisplay(val safeArea: PillBounds, val cameraCenterX: Int?)
internal data class PillPoint(val x: Int, val y: Int)

internal object GlassPillLayout {
    fun position(
        display: PillDisplay,
        width: Int,
        height: Int,
        edge: Int,
        gap: Int,
        draggedPosition: PillPoint?,
    ): PillPoint {
        val area = display.safeArea
        val minX = area.left + edge
        val maxX = (area.right - width - edge).coerceAtLeast(minX)
        val minY = area.top + gap
        val maxY = (area.bottom - height - edge).coerceAtLeast(minY)
        val centerX = display.cameraCenterX ?: (area.left + area.right) / 2
        val x = draggedPosition?.x ?: (centerX - width / 2)
        val y = draggedPosition?.y ?: minY
        return PillPoint(x.coerceIn(minX, maxX), y.coerceIn(minY, maxY))
    }
}
