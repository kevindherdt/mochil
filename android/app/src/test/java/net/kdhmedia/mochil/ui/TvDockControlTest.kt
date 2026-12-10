package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Row
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Stop
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * The dock's buttons used to act only when focus happened to land on their region: the accessibility tree reported
 * `clickable=false focusable=false`, so nothing announced them and a remote could not land on them on purpose. The
 * shared [TvIconButton] now publishes both the action and its name on the clickable node, which is what makes every
 * control in the dock -- and every other icon control on the TV screens -- reachable.
 */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class TvDockControlTest {
    @get:Rule val compose = createComposeRule()

    private fun dock(onToggle: () -> Unit, onExpand: () -> Unit, onStop: () -> Unit) = compose.setContent {
        Row {
            TvIconButton(Icons.Default.Pause, "Pause", onToggle)
            TvIconButton(Icons.Default.PlayArrow, "Play", onToggle)
            TvIconButton(Icons.Default.Stop, "Stop", onStop)
            TvIconButton(Icons.Default.Stop, "Open Now Playing", onExpand)
        }
    }

    @Test fun `every dock control is a focusable, clickable, named target`() {
        dock({}, {}, {})

        listOf("Pause", "Play", "Stop", "Open Now Playing").forEach { label ->
            compose.onNodeWithContentDescription(label)
                // A control focus traversal can reach carries the RequestFocus action; the dock's used to have none,
                // so a remote landed on it only by accident.
                .assert(SemanticsMatcher.keyIsDefined(SemanticsActions.RequestFocus))
                .assertHasClickAction()
        }
    }

    @Test fun `the stop control runs the stop and nothing else`() {
        val events = mutableListOf<String>()
        dock({ events += "toggle" }, { events += "expand" }, { events += "stop" })

        compose.onNodeWithContentDescription("Stop").performClick()

        assertEquals(listOf("stop"), events)
    }
}
