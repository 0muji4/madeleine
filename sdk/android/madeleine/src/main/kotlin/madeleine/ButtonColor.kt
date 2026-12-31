package madeleine

import kotlin.math.pow

private const val WHITE = 0xffffffff.toInt()
private const val BLACK = 0xff000000.toInt()

/** Returns the opaque color of [value], which is # followed by 6 hexadecimal digits. */
internal fun rgb(value: String): Int = BLACK or value.drop(1).toInt(16)

/** Returns the color of the label of a button with [color]: white or black, whichever has the higher contrast ratio of WCAG 2.2. */
internal fun labelColor(color: Int): Int {
    val (red, green, blue) = listOf(16, 8, 0).map { shift ->
        val value = (color shr shift and 0xff) / 255.0
        if (value <= 0.04045) value / 12.92 else ((value + 0.055) / 1.055).pow(2.4)
    }
    val luminance = 0.2126 * red + 0.7152 * green + 0.0722 * blue
    val contrastWithWhite = 1.05 / (luminance + 0.05)
    val contrastWithBlack = (luminance + 0.05) / 0.05
    return if (contrastWithWhite >= contrastWithBlack) WHITE else BLACK
}
