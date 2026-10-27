package net.kdhmedia.bobobooks.ui

import java.nio.file.Files
import java.nio.file.Paths
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvMediaCardEfficiencySourceTest {
    private val source = Files.readString(Paths.get("src/main/java/net/kdhmedia/bobobooks/ui/TvMediaGrid.kt"))

    @Test fun `unfocused cards do not allocate focus graphics modifiers`() {
        assertTrue(source.contains("if (focused) Modifier.scale(TV_CARD_FOCUS_SCALE).zIndex(1f) else Modifier"))
        assertTrue(source.contains("if (focused) Modifier.border(3.dp, MaterialTheme.colorScheme.primary, shape) else Modifier"))
        assertFalse(source.contains("scale(if (focused)"))
        assertFalse(source.contains("border(if (focused)"))
    }
}
