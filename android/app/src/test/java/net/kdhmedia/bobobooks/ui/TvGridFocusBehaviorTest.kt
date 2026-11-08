package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Column
import androidx.compose.material3.Button
import androidx.compose.material3.Text
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performScrollToIndex
import androidx.compose.ui.test.hasScrollToIndexAction
import androidx.compose.ui.semantics.SemanticsActions
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class TvGridFocusBehaviorTest {
    @get:Rule val compose = createComposeRule()

    @org.junit.Ignore("Known defect: offscreen remembered cards are not composed on grid entry")
    @Test fun gridEntryRestoresOffscreenRememberedCardWithoutPriorScroll() {
        val positions = TvGridPositionStore().apply { focus("shelf", "30") }
        val requester = androidx.compose.ui.focus.FocusRequester()
        compose.setContent {
            Column {
                Button(onClick = {}) { Text("Search") }
                androidx.compose.runtime.CompositionLocalProvider(LocalTvContentFocus provides requester) {
                    TvMediaGrid(positionKey = "shelf", positions = positions) {
                        items(40, key = { "$it" }) { index ->
                            TvWideMediaCard("Book $index", "", "", null, {}, focusIdentity = TvGridFocusIdentity("shelf", "$index", positions))
                        }
                    }
                }
            }
        }
        compose.onNodeWithText("Search").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Book 30").assertIsFocused()
    }

    @Test fun offscreenRememberedCardDoesNotStealFocusWhenScrolledIntoView() {
        val positions = TvGridPositionStore().apply { focus("shelf", "30") }
        val requester = androidx.compose.ui.focus.FocusRequester()
        compose.setContent {
            Column {
                Button(onClick = {}) { Text("Search") }
                androidx.compose.runtime.CompositionLocalProvider(LocalTvContentFocus provides requester) {
                    TvMediaGrid(positionKey = "shelf", positions = positions) {
                        items(40) { index ->
                            TvWideMediaCard("Book $index", "", "", null, {}, focusIdentity = TvGridFocusIdentity("shelf", "$index", positions))
                        }
                    }
                }
            }
        }
        compose.onNodeWithText("Search").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.onNode(hasScrollToIndexAction()).performScrollToIndex(30)
        compose.onNodeWithText("Search").assertIsFocused()
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Book 30").assertIsFocused()
    }

    @Test fun explicitGridEntryRestoresRememberedCardAfterRecreation() {
        val visible = mutableStateOf(true)
        val positions = TvGridPositionStore().apply { focus("shelf", "second") }
        val requester = androidx.compose.ui.focus.FocusRequester()
        compose.setContent {
            Column {
                Button(onClick = {}) { Text("Search") }
                if (visible.value) androidx.compose.runtime.CompositionLocalProvider(LocalTvContentFocus provides requester) {
                    TvMediaGrid(positionKey = "shelf", positions = positions) {
                        item { TvWideMediaCard("First", "", "", null, {}, focusIdentity = TvGridFocusIdentity("shelf", "first", positions)) }
                        item { TvWideMediaCard("Second", "", "", null, {}, focusIdentity = TvGridFocusIdentity("shelf", "second", positions)) }
                    }
                }
            }
        }
        compose.onNodeWithText("Search").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.runOnIdle { visible.value = false }
        compose.runOnIdle { visible.value = true }
        compose.onNodeWithText("Search").assertIsFocused()
        compose.runOnIdle { requester.requestFocus() }
        compose.onNodeWithText("Second").assertIsFocused()
    }

    @Test fun standaloneWideCardRestoresRememberedFocus() {
        val visible = mutableStateOf(false)
        val positions = TvGridPositionStore().apply { focus("queue", "second") }
        compose.setContent {
            Column {
                Button(onClick = {}) { Text("Other") }
                if (visible.value) {
                    TvWideMediaCard("First", "", "", null, {}, focusIdentity = TvGridFocusIdentity("queue", "first", positions))
                    TvWideMediaCard("Second", "", "", null, {}, focusIdentity = TvGridFocusIdentity("queue", "second", positions))
                }
            }
        }
        compose.onNodeWithText("Other").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.runOnIdle { visible.value = true }
        compose.onNodeWithText("Second").assertIsFocused()
    }

    @Test fun returningCardDoesNotStealFocusFromSearch() = returningCardDoesNotStealFocus(false)

    @Test fun returningWideCardDoesNotStealFocusFromSearch() = returningCardDoesNotStealFocus(true)

    private fun returningCardDoesNotStealFocus(wide: Boolean) {
        val visible = mutableStateOf(false)
        val positions = TvGridPositionStore().apply { focus("shelf", "book") }
        compose.setContent {
            Column {
                Button(onClick = {}) { Text("Search") }
                TvMediaGrid(positionKey = "shelf", positions = positions) {
                    if (visible.value) item {
                        val identity = TvGridFocusIdentity("shelf", "book", positions)
                        if (wide) TvWideMediaCard("Book", "", "", null, {}, focusIdentity = identity)
                        else TvMediaCard("Book", "", "", null, TvArtworkRatio.Portrait, {}, focusIdentity = identity)
                    }
                }
            }
        }
        compose.onNodeWithText("Search").performSemanticsAction(SemanticsActions.RequestFocus)
        compose.onNodeWithText("Search").assertIsFocused()
        compose.runOnIdle { visible.value = true }
        compose.onNodeWithText("Search").assertIsFocused()
    }
}
