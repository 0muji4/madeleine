package madeleine

import org.junit.Assert.assertEquals
import org.junit.Test

class ButtonColorTest {
    @Test
    fun rgbReturnsTheOpaqueColor() {
        assertEquals(0xff1f3a93.toInt(), rgb("#1f3a93"))
    }

    @Test
    fun labelColorHasTheHigherContrastRatio() {
        val white = 0xffffffff.toInt()
        val black = 0xff000000.toInt()
        val want = mapOf(
            "#c8352b" to white,
            "#1f3a93" to white,
            "#000000" to white,
            // The contrast ratios of these grays with white and with black are the closest to each other.
            "#757575" to white,
            "#767676" to black,
            "#ffd400" to black,
            "#ffffff" to black,
        )

        assertEquals(want, want.mapValues { (color, _) -> labelColor(rgb(color)) })
    }
}
