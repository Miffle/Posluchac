package com.miffle.posluchac.ui.theme

import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.darkColorScheme
import androidx.compose.runtime.Composable
import androidx.compose.ui.graphics.Color

val BgPrimary = Color(0xFF131210)
val BgSecondary = Color(0xFF191815)
val BgTertiary = Color(0xFF201E1B)
val SurfaceCard = Color(0xFF262420)
val SurfaceElevated = Color(0xFF312E29)
val AccentAmber = Color(0xFFE08A44)
val AccentAmberHover = Color(0xFFEC9A57)
val AccentText = Color(0xFF14110E)
val TextPrimary = Color(0xFFF0ECE4)
val TextSecondary = Color(0xFFA39B8E)
val TextMuted = Color(0xFF70695E)
val DangerRed = Color(0xFFD9534F)
val SuccessGreen = Color(0xFF74A870)
val BorderSubtle = Color(0x14F0ECE4)

private val PosluchacDarkScheme = darkColorScheme(
    primary = AccentAmber,
    onPrimary = AccentText,
    secondary = AccentAmberHover,
    onSecondary = AccentText,
    background = BgPrimary,
    onBackground = TextPrimary,
    surface = BgSecondary,
    onSurface = TextPrimary,
    surfaceVariant = SurfaceCard,
    onSurfaceVariant = TextSecondary,
    error = DangerRed,
    onError = Color.White,
    outline = BorderSubtle
)

@Composable
fun PosluchacTheme(content: @Composable () -> Unit) {
    MaterialTheme(
        colorScheme = PosluchacDarkScheme,
        content = content
    )
}
