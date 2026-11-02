package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp

internal typealias HeaderActionsContent = @Composable RowScope.() -> Unit

/** Where a library screen hands its search and layout icons up to the row that holds the library switcher; null when there is no such row. */
internal val LocalHeaderActions = staticCompositionLocalOf<((HeaderActionsContent?) -> Unit)?> { null }

/**
 * Icons that belong at the right of the switcher row, so they cost no row of their own and the covers start higher.
 * Where the switcher row is not shown (wide layouts) they stay in a thin row of their own.
 */
@Composable
internal fun HeaderActions(content: HeaderActionsContent) {
    val slot = LocalHeaderActions.current
    if (slot == null) {
        Row(Modifier.fillMaxWidth().padding(horizontal = 12.dp), horizontalArrangement = Arrangement.End, verticalAlignment = Alignment.CenterVertically, content = content)
        return
    }
    // The slot gets one stable wrapper that reads the latest content, so a tap always sees the state of the screen as it is now.
    val latest by rememberUpdatedState(content)
    DisposableEffect(slot) {
        slot { latest(this) }
        onDispose { slot(null) }
    }
}
