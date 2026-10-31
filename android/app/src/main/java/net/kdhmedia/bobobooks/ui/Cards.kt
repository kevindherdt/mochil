package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp

private val CardShape = RoundedCornerShape(16.dp)

/** A Home row as a card: the same quiet surface and hairline border the web cards use, so lists read as one design. */
@Composable
internal fun Modifier.homeCard(): Modifier = this
    .fillMaxWidth()
    .padding(horizontal = 16.dp, vertical = 2.dp)
    .clip(CardShape)
    .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = .55f))
    .border(BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = .22f)), CardShape)

/** One rounded surface holding a settings tab's sections. */
@Composable
internal fun SettingsSurface(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    Column(
        modifier.fillMaxWidth().padding(top = 14.dp, bottom = 24.dp).clip(CardShape)
            .background(MaterialTheme.colorScheme.surfaceVariant.copy(alpha = .45f))
            .border(BorderStroke(1.dp, MaterialTheme.colorScheme.outline.copy(alpha = .22f)), CardShape)
            .padding(horizontal = 8.dp, vertical = 12.dp),
        content = content,
    )
}

/** A small label with a state in it: always words, never colour alone, so it reads on e-ink. */
@Composable
internal fun StatusPill(text: String, positive: Boolean = false, modifier: Modifier = Modifier) {
    val tone = if (positive) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant
    Text(
        text,
        modifier.clip(RoundedCornerShape(50)).background(tone.copy(alpha = .16f)).padding(horizontal = 10.dp, vertical = 3.dp),
        style = MaterialTheme.typography.labelMedium, fontWeight = FontWeight.SemiBold, color = tone,
    )
}
