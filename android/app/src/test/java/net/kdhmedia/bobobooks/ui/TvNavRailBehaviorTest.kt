package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.getUnclippedBoundsInRoot
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.input.key.Key
import net.kdhmedia.bobobooks.catalogue.LibrarySummary
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.unit.dp
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class TvNavRailBehaviorTest {
    @get:Rule val compose = createComposeRule()

    @Test fun collapsedRailIsCompactAndExpandsOnFocus() {
        val requester = FocusRequester()
        compose.setContent {
            Box(Modifier.fillMaxSize()) {
                Box(Modifier.padding(start = TvNavRailWidth).testTag("content")) {
                    Button(onClick = {}) { Text("Content") }
                }
                TvNavRail(emptyList(), TV_RAIL_HOME, {}, {}, {}, {}, requester, Modifier.testTag("rail"))
            }
        }
        compose.onNodeWithText("Content").performSemanticsAction(SemanticsActions.RequestFocus)
        val collapsedBounds = compose.onNodeWithTag("rail").getUnclippedBoundsInRoot()
        val collapsed = collapsedBounds.right - collapsedBounds.left
        assertTrue("Collapsed rail must leave room for content: $collapsed", collapsed <= 72.dp)
        val contentBefore = compose.onNodeWithTag("content").getUnclippedBoundsInRoot()
        compose.runOnIdle { requester.requestFocus() }
        val expandedBounds = compose.onNodeWithTag("rail").getUnclippedBoundsInRoot()
        val expanded = expandedBounds.right - expandedBounds.left
        assertTrue("Focused rail must expand for labels: $expanded", expanded > collapsed)
        val contentAfter = compose.onNodeWithTag("content").getUnclippedBoundsInRoot()
        assertTrue("Content must not move when rail opens", contentBefore == contentAfter)
        assertTrue("Open rail overlays content", expandedBounds.right > contentAfter.left)
        compose.onNodeWithText("Content").performSemanticsAction(SemanticsActions.RequestFocus)
        val after = compose.onNodeWithTag("rail").getUnclippedBoundsInRoot()
        assertTrue("Rail must collapse after focus leaves", after.right - after.left <= 72.dp)
    }

    @Test fun selectedLibraryRegainsFocusAfterReturningFromContent() {
        val requester = FocusRequester()
        val selected = mutableStateOf(TV_RAIL_HOME)
        val library = LibrarySummary("books", "Books", "books", 0)
        compose.setContent {
            Box(Modifier.fillMaxSize()) {
                Box(Modifier.padding(start = TvNavRailWidth)) { Button(onClick = {}) { Text("Content") } }
                TvNavRail(listOf(library), selected.value, { selected.value = TV_RAIL_HOME },
                    { selected.value = tvRailLibraryKey(it.id) }, { selected.value = TV_RAIL_SETTINGS }, {}, requester)
            }
        }
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Home").performKeyInput { keyDown(Key.DirectionDown); keyUp(Key.DirectionDown) }
        compose.onNodeWithText("Books").assertIsFocused()
        compose.onNodeWithText("Books").performKeyInput { keyDown(Key.DirectionCenter); keyUp(Key.DirectionCenter) }
        compose.runOnIdle { assertTrue(selected.value == tvRailLibraryKey("books")) }
        compose.onNodeWithText("Content").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.onNodeWithContentDescription("Books").assertExists()
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Books").assertIsFocused()
    }

    @Test fun selectedEntryAndBackRetainExistingNavigation() {
        val requester = FocusRequester()
        var settings = 0
        var backs = 0
        compose.setContent {
            TvNavRail(emptyList(), TV_RAIL_HOME, {}, {}, { settings++ }, { backs++ }, requester)
        }
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Home").assertIsFocused()
        compose.onNodeWithText("Settings").performClick()
        compose.runOnIdle { assertTrue("Settings should navigate", settings == 1) }
        compose.onNodeWithText("Home").performKeyInput { keyDown(Key.Back); keyUp(Key.Back) }
        compose.runOnIdle { assertTrue("Back should invoke shell navigation once", backs == 1) }
    }
}
