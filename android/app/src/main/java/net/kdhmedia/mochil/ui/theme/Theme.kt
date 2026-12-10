package net.kdhmedia.mochil.ui.theme

import android.os.Build
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.ColorScheme
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.material3.dynamicDarkColorScheme
import androidx.compose.material3.dynamicLightColorScheme
import androidx.compose.material3.lightColorScheme
import androidx.compose.material3.Typography
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.unit.sp
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext

private fun dark(primary: Long, background: Long, surface: Long, raised: Long, text: Long = 0xFFF4EEE6, muted: Long = 0xFFB8AEA3, line: Long, ink: Long): ColorScheme {
    val accent = Color(primary)
    val foreground = Color(text)
    val raisedSurface = Color(raised)
    return darkColorScheme(
        primary = accent,
        onPrimary = Color(ink),
        primaryContainer = accent.copy(alpha = .24f).compositeOver(raisedSurface),
        onPrimaryContainer = foreground,
        secondaryContainer = raisedSurface,
        onSecondaryContainer = foreground,
        background = Color(background),
        onBackground = foreground,
        surface = Color(surface),
        onSurface = foreground,
        surfaceVariant = raisedSurface,
        onSurfaceVariant = Color(muted),
        outline = Color(muted),
        // The web's --color-line: the hairline round a card and between rows.
        outlineVariant = Color(line),
    )
}

private fun light(primary: Long, background: Long, surface: Long, raised: Long, text: Long = 0xFF241F1A, muted: Long = 0xFF72675D, line: Long, ink: Long): ColorScheme {
    val accent = Color(primary)
    val foreground = Color(text)
    val raisedSurface = Color(raised)
    return lightColorScheme(
        primary = accent,
        onPrimary = Color(ink),
        primaryContainer = accent.copy(alpha = .14f).compositeOver(raisedSurface),
        onPrimaryContainer = foreground,
        secondaryContainer = raisedSurface,
        onSecondaryContainer = foreground,
        background = Color(background),
        onBackground = foreground,
        surface = Color(surface),
        onSurface = foreground,
        surfaceVariant = raisedSurface,
        onSurfaceVariant = Color(muted),
        outline = Color(muted),
        // The web's --color-line: the hairline round a card and between rows.
        outlineVariant = Color(line),
    )
}

// Mochil's own palettes, read from GeneratedTokens.kt (generated from design/tokens.json) instead of hand-mirrored
// hex. This is what stops phone and web drifting apart: Compose's Tide used to be a different colour from the web's
// (#45DCD4/#334246 here vs the web's #38e0c6/#0b2b2c) because nothing enforced the two stayed equal — found and
// fixed 21 Nov 2026. One edit to tokens.json now reaches both.
private fun darkFrom(c: GeneratedTokens.Mode): ColorScheme = dark(c.accent, c.bg, c.surface, c.raised, c.text, c.muted, c.line, c.accentInk)
private fun lightFrom(c: GeneratedTokens.Mode): ColorScheme = light(c.accent, c.bg, c.surface, c.raised, c.text, c.muted, c.line, c.accentInk)

// Mochil's own palettes, read from GeneratedTokens.kt (generated from design/tokens.json) instead of hand-mirrored
// hex. This is what stops phone and web drifting apart: Compose's Tide used to be a different colour from the web's
// (#45DCD4/#334246 here vs the web's #38e0c6/#0b2b2c) because nothing enforced the two stayed equal — found and
// fixed 21 Nov 2026. One edit to tokens.json now reaches both.

/** Whether animations are switched off (the default on e-ink screens). Screens use [MotionVisibility] and [scrollTo] instead of animating directly. */
val LocalReduceMotion = staticCompositionLocalOf { false }
val LocalEInkPalette = staticCompositionLocalOf { false }

@Composable
fun MochilTheme(selection: AppThemeSelection? = null, glow: Boolean = true, cinema: Boolean = false, content: @Composable () -> Unit) {
    val context = LocalContext.current
    val chosen = selection ?: remember(context) { AppThemePreferences(context).load() }
    val isDark = when (chosen.mode) { AppThemeMode.System -> isSystemInDarkTheme(); AppThemeMode.Dark -> true; AppThemeMode.Light -> false }
    val picked = paletteScheme(chosen.palette, isDark || cinema)
    val colors = if (cinema) picked.asCinema() else picked
    CompositionLocalProvider(
        LocalReduceMotion provides chosen.reduceMotion,
        LocalEInkPalette provides chosen.palette.isEInk,
    ) {
        MaterialTheme(colorScheme = colors, typography = if (cinema) TvTypography else PhoneTypography) {
            // Every theme but e-ink wears a faint glow of its own accent, like the web; it sits over the screen and never takes touches.
            // The Box is unconditional on purpose: the glow used to be added by wrapping the content, so
            // crossing the e-ink boundary moved the content to a different call site, disposed the whole
            // app shell and dropped its rememberSaveable state. Changing the palette must not rebuild the
            // screen, only recolour it.
            Box(Modifier.fillMaxSize()) {
                content()
                if (glow && !chosen.palette.isEInk) ThemeGlow(isDark, null)
            }
        }
    }
}

/** On a TV the room is dim and the artwork carries the colour, so the base goes near-black and keeps only the theme's accent. */
/** The scheme a palette resolves to before the TV treatment. Also the seam the TV tests assert on. */
internal fun paletteScheme(palette: AppPalette, dark: Boolean): ColorScheme {
    // Rendered by the mode it will actually be seen in: a light-only palette (Latte) has no dark half, so asking it for
    // one returns its light colours and the scheme is built as a light scheme rather than a dark scheme wearing light hex.
    val asLight = palette.definesLight && (!palette.definesDark || !dark)
    return if (asLight) lightFrom(palette.tokens.mode(dark)) else darkFrom(palette.tokens.mode(dark))
}

internal fun ColorScheme.asCinema(): ColorScheme {
    // The ten-foot base used to be one fixed navy (#0C0D12) whatever theme was picked, so on a TV
    // every palette differed only in its accent and the screen never looked like the theme at all.
    // It now keeps the palette's own hue and pushes it down to near-black: a TV is watched in a dark
    // room and the artwork should carry the colour, but the page still belongs to the theme.
    // A light palette (e-ink) is pushed much further, because a light page at ten feet is
    // simply blinding and nothing on screen can be read against it.
    val dark = if (background.luminance() < .18f) background else lerp(background, Color.Black, .84f)
    val base = lerp(dark, Color.Black, .48f)
    // Cards and rails step up from the base rather than from the phone's surface, so the steps stay
    // in the same hue and keep the same gaps as the old fixed values did.
    val card = lerp(base, Color.White, .045f)
    val raised = lerp(base, Color.White, .11f)
    val primary = this.primary
    val ink = lerp(base, Color.White, .94f)
    val muted = lerp(base, Color.White, .64f)
    // Every palette needs its own tertiary: leaving it unset made all ten fall back to
    // Material's baseline pink (#EFB8C8), which is what the backdrop wash was painting.
    val wash = primary.copy(alpha = .55f).compositeOver(base)
    return copy(
        background = base, surface = card, surfaceVariant = raised, secondaryContainer = raised,
        tertiary = wash, onTertiary = base,
        primaryContainer = primary.copy(alpha = .22f).compositeOver(raised),
        onBackground = ink, onSurface = ink, onPrimaryContainer = Color.White,
        onSurfaceVariant = muted, outline = muted,
        // A dark accent disappears against a dark base, so lift it toward white once here rather
        // than overriding it per palette, which had drifted out of step with the palette list.
        // This used to composite an *opaque* accent over a translucent white, which is just the
        // accent again, so the lift never happened: a near-black accent stayed invisible on a
        // TV and its buttons read as blank.
        primary = if (primary.luminance() < .35f) lerp(primary, Color.White, .5f) else primary,
        onPrimary = base,
    )
}

@Composable
private fun ThemeGlow(dark: Boolean, secondary: Color?) {
    val accent = MaterialTheme.colorScheme.primary
    val amber = secondary ?: accent
    Box(Modifier.fillMaxSize().drawWithCache {
        val first = Brush.radialGradient(listOf(accent.copy(alpha = if (dark) .16f else .10f), Color.Transparent), center = Offset(size.width * .15f, size.height * .08f), radius = size.maxDimension * .7f)
        val second = Brush.radialGradient(listOf(amber.copy(alpha = if (dark) .12f else .08f), Color.Transparent), center = Offset(size.width * .88f, size.height * .92f), radius = size.maxDimension * .65f)
        onDrawWithContent { drawRect(first); drawRect(second) }
    })
}

/** The colour a theme family is known by, for the little dot beside its name in Settings. */
fun AppPalette.swatch(dark: Boolean): Color = Color(tokens.swatch(dark))

/** The page colour of a palette, for the swatch that previews it; the accent shows as the dot inside. */
fun AppPalette.backdrop(dark: Boolean): Color = paletteScheme(this, dark).background

/** Built once: the families load their font files on first use, and a theme change must not rebuild them. */
private val PhoneTypography by lazy { mochilTypography() }

/**
 * The 10-foot type ramp. These numbers are measured off the reference sheet, not chosen by eye: on a 960x540dp set the
 * home hero title is 28sp (it was 37.5dp), the metadata line under it 12-13sp (was 21dp), a section header 14sp
 * uppercase (was 16-18dp sentence case), a card title 13sp (was 21dp) and card metadata 11sp (was 21dp). The old ramp
 * was 1.3-1.5x what a television needs, and the cost was a third of the screen spent on text.
 *
 * Nothing here goes below 11sp: across a room that is the readability floor, not a target. `labelLarge` is also the
 * section-label size (see [sectionLabel]) and the corner clock, so all three move together.
 *
 * The roles run strictly large to small in their declared order (displaySmall 32 down to labelSmall 11), because screens
 * rely on that order: a page headline must never be smaller than something drawn inside the page. A hero has its own
 * name, [heroTitle], and a size is never patched onto a role at a call site - name a token here instead.
 * `TvTypographyTest` guards both.
 */
internal val TvTypography = Typography(
    displaySmall = TextStyle(fontSize = 32.sp, lineHeight = 38.sp, fontWeight = FontWeight.SemiBold, letterSpacing = (-0.5).sp),
    headlineLarge = TextStyle(fontSize = 28.sp, lineHeight = 34.sp, fontWeight = FontWeight.SemiBold),
    headlineMedium = TextStyle(fontSize = 24.sp, lineHeight = 30.sp, fontWeight = FontWeight.SemiBold),
    headlineSmall = TextStyle(fontSize = 22.sp, lineHeight = 28.sp, fontWeight = FontWeight.SemiBold),
    titleLarge = TextStyle(fontSize = 20.sp, lineHeight = 26.sp, fontWeight = FontWeight.Medium),
    titleMedium = TextStyle(fontSize = 15.sp, lineHeight = 20.sp, fontWeight = FontWeight.Medium),
    titleSmall = TextStyle(fontSize = 13.sp, lineHeight = 17.sp, fontWeight = FontWeight.Medium),
    bodyLarge = TextStyle(fontSize = 15.sp, lineHeight = 21.sp),
    bodyMedium = TextStyle(fontSize = 13.sp, lineHeight = 18.sp),
    bodySmall = TextStyle(fontSize = 11.sp, lineHeight = 15.sp),
    labelLarge = TextStyle(fontSize = 14.sp, lineHeight = 18.sp, fontWeight = FontWeight.Medium),
    labelMedium = TextStyle(fontSize = 12.sp, lineHeight = 16.sp, fontWeight = FontWeight.Medium, letterSpacing = 0.4.sp),
    labelSmall = TextStyle(fontSize = 11.sp, lineHeight = 15.sp, fontWeight = FontWeight.Medium, letterSpacing = 0.5.sp),
)

/**
 * A section label: 14sp, uppercase, 0.08em of tracking. The rails used to head their rows in 21sp sentence case, which
 * read as a paragraph break where the reference sheet draws a thin strip; the uppercase is what makes a 14sp line read
 * as a label rather than as truncated body copy. Callers pass the row name through [sectionLabel] so the case and the
 * tracking live here and not at forty call sites.
 */
internal fun sectionLabel(value: String): String = value.uppercase()
internal val SectionLabelTracking = 1.1.sp

/** The title of a hero, on every TV screen that has one (Home, movie and show detail, the synopsis dialog): 28sp. */
internal val heroTitle = TextStyle(fontSize = 28.sp, lineHeight = 34.sp, fontWeight = FontWeight.SemiBold)

/**
 * Settings used to run one step denser than the shelves, because the shelf ramp was built for reading a poster wall from
 * a couch and a category list at that size read as magnified. The shelf ramp is now the dense one (15sp body, 14sp
 * labels, 13sp captions), so the seam stays - a screen can still be retuned here - but it no longer diverges: what a
 * person sees in Settings is what they see in the library, which is the point of applying type by token. The page
 * heading is `headlineMedium` (24sp), the same role the library page uses.
 */
internal val TvSettingsTypography = TvTypography
