package net.kdhmedia.mochil.ui.theme

import androidx.compose.material3.Typography
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.Font
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontVariation
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.em
import androidx.compose.ui.unit.sp
import net.kdhmedia.mochil.R

/**
 * The two families the web is set in (design/tokens.json typeFamily): Source Sans for everything you read or tap,
 * Newsreader for the large headings and the card titles. Both are the web's own variable fonts converted to TTF, so one
 * file serves every weight; minSdk 26 is the first Android that applies a variation, so the weight is real on every
 * device we ship to.
 */
object MochilFonts {
    /** 430 is the web's body weight (`font: 430 16px/1.5`), a hair above regular so small text holds up on a dim screen. */
    private val weights = listOf(400, 430, 500, 600, 700)

    val ui: FontFamily = FontFamily(
        weights.map { w -> Font(R.font.source_sans, FontWeight(w), variationSettings = FontVariation.Settings(FontVariation.weight(w))) },
    )
    val display: FontFamily = FontFamily(
        weights.map { w -> Font(R.font.newsreader, FontWeight(w), variationSettings = FontVariation.Settings(FontVariation.weight(w))) },
    )
}

private val Body = FontWeight(430)

private fun ui(size: TextUnit, line: TextUnit, weight: FontWeight = Body) =
    TextStyle(fontFamily = MochilFonts.ui, fontSize = size, lineHeight = line, fontWeight = weight, letterSpacing = 0.sp)

private fun display(size: TextUnit, line: TextUnit) =
    TextStyle(fontFamily = MochilFonts.display, fontSize = size, lineHeight = line, fontWeight = FontWeight.Medium, letterSpacing = 0.sp)

/** The phone/tablet type scale: Material's slots filled from the web's size tokens, so a `bodyMedium` here is the web's 14. */
fun mochilTypography(): Typography = Typography(
    displayLarge = display(MochilFontSize.s30, 36.sp),
    displayMedium = display(MochilFontSize.s30, 36.sp),
    displaySmall = display(MochilFontSize.s26, 32.sp),
    headlineLarge = display(MochilFontSize.s30, 36.sp),
    headlineMedium = display(MochilFontSize.s26, 32.sp),
    headlineSmall = display(MochilFontSize.s22, 28.sp),
    titleLarge = ui(MochilFontSize.s22, 28.sp, FontWeight.SemiBold),
    titleMedium = ui(MochilFontSize.s16, 24.sp, FontWeight.SemiBold),
    titleSmall = ui(MochilFontSize.s14, 20.sp, FontWeight.SemiBold),
    bodyLarge = ui(MochilFontSize.s16, 24.sp),
    bodyMedium = ui(MochilFontSize.s14, 20.sp),
    bodySmall = ui(MochilFontSize.s12, 16.sp),
    labelLarge = ui(MochilFontSize.s14, 20.sp, FontWeight.SemiBold),
    labelMedium = ui(MochilFontSize.s12, 16.sp, FontWeight.SemiBold),
    labelSmall = ui(MochilFontSize.s11, 16.sp, FontWeight.Medium),
)

/**
 * The styles that have no Material slot to sit in, so all three card families set their text from one place
 * (web/src/ui/BookCard.module.css `.title` and `.author`).
 */
object MochilType {
    /**
     * A card's title: the reading face at 14/500, leading 1.25 and the web's -0.01em tracking. Two lines' worth of room
     * is reserved by the callers' `minLines = 2`, which is what puts every author line in a row on the same baseline.
     * Its colour is set by the callers too (see [cardAuthor]): a card draws its own background and so never has a
     * `Surface` supplying `LocalContentColor`, which defaults to black.
     */
    val cardTitle: TextStyle =
        display(MochilFontSize.s14, (MochilFontSize.s14.value * 1.25f).sp).copy(letterSpacing = (-0.01f).em)

    /** A card's author line: 11.5 at the body weight, the size and weight the web's `.author` inherits. */
    val cardAuthor: TextStyle = ui(MochilFontSize.s11, (MochilFontSize.s11.value * 1.5f).sp)
}
