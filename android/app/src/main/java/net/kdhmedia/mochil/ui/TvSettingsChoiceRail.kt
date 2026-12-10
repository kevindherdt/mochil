package net.kdhmedia.mochil.ui

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.ui.unit.dp

/**
 * A bounded, focus-following option rail for ten-foot settings surfaces.
 *
 * It wraps rather than scrolls sideways. The theme family offers eight choices and a single row ran the last chip past
 * the right edge of a 960dp panel, so `Latte` was reachable only by guessing it was out there; wrapping keeps every
 * choice on screen and inside the safe margin, which is worth a row of height on a sofa.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun <T> TvSettingsChoiceRail(
    choices: List<T>,
    selected: (T) -> Boolean,
    label: (T) -> String,
    key: (T) -> Any,
    onSelect: (T) -> Unit,
    modifier: Modifier = Modifier,
) {
    FlowRow(
        modifier = modifier.padding(end = 28.dp).focusRestorer().focusGroup(),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        choices.forEach { choice ->
            key(key(choice)) {
                FilterChip(
                    selected = selected(choice),
                    onClick = { onSelect(choice) },
                    label = { Text(label(choice), maxLines = 1) },
                    modifier = Modifier.heightIn(min = 48.dp).tvFocusBorder(),
                )
            }
        }
    }
}
