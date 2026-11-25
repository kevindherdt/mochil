package net.kdhmedia.mochil.ui.kit

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextOverflow
import net.kdhmedia.mochil.ui.theme.MochilChrome
import net.kdhmedia.mochil.ui.theme.MochilRadius
import net.kdhmedia.mochil.ui.theme.MochilSpace

internal data class PillItem(val id: String, val label: String)

/**
 * The web's PillRow (web/src/ui/PillRow.module.css): a row of single-choice pills that scrolls sideways when it does
 * not fit. The idle pill is the surface colour with a hairline; the active one is the accent fill with no border, and
 * its label keeps the same weight as the others so nothing shouts.
 */
@Composable
internal fun PillRow(items: List<PillItem>, activeId: String?, onSelect: (String) -> Unit, modifier: Modifier = Modifier, role: Role = Role.RadioButton) {
    Row(
        modifier.fillMaxWidth().horizontalScroll(rememberScrollState()).selectableGroup(),
        horizontalArrangement = Arrangement.spacedBy(MochilSpace.s8),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        items.forEach { item -> Pill(item.label, selected = item.id == activeId, onClick = { onSelect(item.id) }, role = role) }
    }
}

/**
 * Drawn at the token height (24) so a row of them is as slim as the mock-up, but the touch target is a full 44 by 44: the
 * outer box takes the tap and the pill sits centred in it, so a short label such as "Dark" is not a narrow target. A minimum, not a fixed height, so large text grows the pill.
 */
@Composable
internal fun Pill(label: String, selected: Boolean, onClick: () -> Unit, modifier: Modifier = Modifier, role: Role = Role.RadioButton) {
    val scheme = MaterialTheme.colorScheme
    val shape = RoundedCornerShape(MochilRadius.pill)
    Box(
        modifier.heightIn(min = MochilChrome.touchMin).widthIn(min = MochilChrome.touchMin).selectable(selected = selected, role = role, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) {
        Box(
            Modifier
                .heightIn(min = MochilChrome.pillHeight)
                .clip(shape)
                .background(if (selected) scheme.primary else scheme.surface)
                .then(if (selected) Modifier else Modifier.border(MochilChrome.hairline, scheme.outlineVariant, shape))
                .padding(horizontal = MochilSpace.s8),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                label,
                style = MaterialTheme.typography.labelSmall,
                color = if (selected) scheme.onPrimary else scheme.onSurface,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
        }
    }
}
