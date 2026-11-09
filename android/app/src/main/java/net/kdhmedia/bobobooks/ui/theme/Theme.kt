package net.kdhmedia.bobobooks.ui.theme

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
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.drawWithCache
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.platform.LocalContext

private fun dark(primary: Long, background: Long, surface: Long, raised: Long, text: Long = 0xFFF4EEE6, muted: Long = 0xFFB8AEA3): ColorScheme {
    val accent = Color(primary)
    val foreground = Color(text)
    val raisedSurface = Color(raised)
    return darkColorScheme(
        primary = accent,
        onPrimary = Color(background),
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
    )
}

private fun light(primary: Long, background: Long, surface: Long, raised: Long, text: Long = 0xFF241F1A, muted: Long = 0xFF72675D): ColorScheme {
    val accent = Color(primary)
    val foreground = Color(text)
    val raisedSurface = Color(raised)
    return lightColorScheme(
        primary = accent,
        onPrimary = Color.White,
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
    )
}

private val TwilightDark = dark(0xFFB9A6FF, 0xFF2C2A40, 0xFF353350, 0xFF413E60, 0xFFEFEDF8, 0xFFBAB7D4)
private val TwilightLight = light(0xFF5A47C2, 0xFFE8E6F2, 0xFFF2F0F9, 0xFFDAD7EC, 0xFF26233B, 0xFF5D5A7B)
private val Espresso = dark(0xFFF09A72, 0xFF211D1A, 0xFF2A2521, 0xFF352F2A, muted = 0xFFC0B3A6)
private val Oat = light(0xFFBD5232, 0xFFF1E8DC, 0xFFF8F0E6, 0xFFE6DACB)
private val EInkDark = dark(0xFFFFFFFF, 0xFF000000, 0xFF000000, 0xFF171717, 0xFFFFFFFF, 0xFFC9C9C9)
private val EInkLight = light(0xFF111111, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFEEEEEE, 0xFF111111, 0xFF4A4A4A)
private val ManjaroDark = dark(0xFF35BF85, 0xFF20242B, 0xFF292E35, 0xFF343A42, muted = 0xFFB3BEB9)
private val ManjaroLight = light(0xFF16865B, 0xFFF1F5F3, 0xFFFFFFFF, 0xFFE2EBE7, muted = 0xFF586B62)
private val UbuntuDark = dark(0xFFE95420, 0xFF24151E, 0xFF321D29, 0xFF432637, muted = 0xFFCFB5BF)
private val UbuntuLight = light(0xFFC64114, 0xFFF8F2F0, 0xFFFFFFFF, 0xFFEFE1DC, muted = 0xFF765B64)
private val MaterialDark = dark(0xFFADC6FF, 0xFF111318, 0xFF191C22, 0xFF252932, 0xFFE4E6EE, 0xFFC2C6D0)
private val MaterialLight = light(0xFF3F5F90, 0xFFF9F9FF, 0xFFFFFFFF, 0xFFE8EAF2, 0xFF1A1B20, 0xFF5F636C)

/** Whether animations are switched off (the default on e-ink screens). Screens use [MotionVisibility] and [scrollTo] instead of animating directly. */
val LocalReduceMotion = staticCompositionLocalOf { false }
val LocalEInkPalette = staticCompositionLocalOf { false }

@Composable
fun BoboBooksTheme(selection: AppThemeSelection? = null, glow: Boolean = true, cinema: Boolean = false, content: @Composable () -> Unit) {
    val context = LocalContext.current
    val chosen = selection ?: remember(context) { AppThemePreferences(context).load() }
    val isDark = when (chosen.mode) { AppThemeMode.System -> isSystemInDarkTheme(); AppThemeMode.Dark -> true; AppThemeMode.Light -> false }
    val picked: ColorScheme = when (chosen.palette) {
        AppPalette.Twilight -> if (isDark || cinema) TwilightDark else TwilightLight
        AppPalette.BoboBooks -> if (isDark || cinema) Espresso else Oat
        AppPalette.EInk -> if (isDark || cinema) EInkDark else EInkLight
        AppPalette.Manjaro -> if (isDark || cinema) ManjaroDark else ManjaroLight
        AppPalette.Ubuntu -> if (isDark || cinema) UbuntuDark else UbuntuLight
        AppPalette.Material -> when { Build.VERSION.SDK_INT >= Build.VERSION_CODES.S && isDark -> dynamicDarkColorScheme(context); Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> dynamicLightColorScheme(context); isDark -> MaterialDark; else -> MaterialLight }
    }
    val colors = if (cinema) picked.asCinema(if (chosen.palette == AppPalette.Twilight) Color(0xFFF0A35A) else null) else picked
    CompositionLocalProvider(
        LocalReduceMotion provides chosen.reduceMotion,
        LocalEInkPalette provides (chosen.palette == AppPalette.EInk),
    ) {
        MaterialTheme(colorScheme = colors) {
            // Every theme but e-ink wears a faint glow of its own accent, like the web (Twilight adds amber); it sits over the screen and never takes touches.
            if (glow && chosen.palette != AppPalette.EInk) Box(Modifier.fillMaxSize()) { content(); ThemeGlow(isDark, if (chosen.palette == AppPalette.Twilight) Color(0xFFF0A35A) else null) } else content()
        }
    }
}

/** On a TV the room is dim and the artwork carries the colour, so the base goes near-black and keeps only the theme's accent. */
private fun ColorScheme.asCinema(accentOverride: Color? = null): ColorScheme {
    val primary = accentOverride ?: this.primary
    val base = Color(0xFF0C0D12)
    val card = Color(0xFF171921)
    val raised = Color(0xFF232632)
    return copy(
        background = base, surface = card, surfaceVariant = raised, secondaryContainer = raised,
        primaryContainer = primary.copy(alpha = .22f).compositeOver(raised),
        onBackground = Color(0xFFF3F4F8), onSurface = Color(0xFFF3F4F8), onPrimaryContainer = Color(0xFFFFFFFF),
        onSurfaceVariant = Color(0xFFADB1C2), outline = Color(0xFFADB1C2),
        primary = if (primary.luminance() < .35f) primary.copy(alpha = 1f).compositeOver(Color.White.copy(alpha = .35f)) else primary,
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
fun AppPalette.swatch(dark: Boolean): Color = when (this) {
    AppPalette.Twilight -> if (dark) TwilightDark else TwilightLight
    AppPalette.BoboBooks -> if (dark) Espresso else Oat
    AppPalette.EInk -> if (dark) EInkDark else EInkLight
    AppPalette.Manjaro -> if (dark) ManjaroDark else ManjaroLight
    AppPalette.Ubuntu -> if (dark) UbuntuDark else UbuntuLight
    AppPalette.Material -> if (dark) MaterialDark else MaterialLight
}.primary
