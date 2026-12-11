package net.kdhmedia.mochil.ui

import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The chooser's per-size count is a setting: it survives a restart, and a stored value outside the choices falls back. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35])
class VersionViewStoreTest {
    private val context get() = ApplicationProvider.getApplicationContext<android.content.Context>()

    @Test fun theCountDefaultsToTwentyFiveAndIsKept() {
        context.getSharedPreferences("video-version-view", 0).edit().clear().commit()
        assertEquals(25, VersionViewStore(context).read().perTier)
        VersionViewStore(context).write(VersionView(perTier = 50))
        assertEquals(50, VersionViewStore(context).read().perTier)
    }

    @Test fun aValueThatIsNotOneOfTheChoicesFallsBack() {
        context.getSharedPreferences("video-version-view", 0).edit().putInt("perTier", 7).commit()
        assertEquals(25, VersionViewStore(context).read().perTier)
    }
}
