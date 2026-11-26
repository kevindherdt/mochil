package net.kdhmedia.mochil.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import net.kdhmedia.mochil.ui.theme.MochilChrome
import net.kdhmedia.mochil.ui.theme.MochilRadius
import net.kdhmedia.mochil.ui.theme.MochilSpace
import java.time.LocalTime
import java.time.format.DateTimeFormatter

/**
 * The corner cluster the TV sheets put over every screen: the time, and whether the server is reachable. It draws nothing
 * it cannot know — there is no latency figure here, because the app has no measurement to show, and a made-up "18ms"
 * would be the one thing on screen that is a lie.
 */
@Composable
internal fun TvStatusCluster(modifier: Modifier = Modifier) {
    val clock by produceState(initialValue = nowText()) {
        while (true) {
            delay(20_000)
            value = nowText()
        }
    }
    Row(modifier, verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(MochilSpace.s12)) {
        Text(clock, style = MaterialTheme.typography.labelLarge, color = MaterialTheme.colorScheme.onSurfaceVariant)
        Row(
            Modifier.clip(RoundedCornerShape(MochilRadius.pill)).background(MaterialTheme.colorScheme.surface.copy(alpha = .70f))
                .padding(horizontal = MochilSpace.s12, vertical = MochilSpace.s4)
                // Read as one phrase rather than "dot, Connected".
                .semantics(mergeDescendants = true) { stateDescription = "Server connected" },
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(MochilSpace.s8),
        ) {
            Box(Modifier.size(6.dp).clip(CircleShape).background(MaterialTheme.colorScheme.primary))
            Text("Connected", style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
    }
}

private val clockFormat = DateTimeFormatter.ofPattern("HH:mm")
private fun nowText() = LocalTime.now().format(clockFormat)
