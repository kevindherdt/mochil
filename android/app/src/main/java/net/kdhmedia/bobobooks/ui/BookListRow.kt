package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.catalogue.BookSummary
import net.kdhmedia.bobobooks.catalogue.ReadingStatus
import net.kdhmedia.bobobooks.catalogue.readingStatus

/**
 * One book in the list layout: a flat row with a small cover, the title, the author and a short line for where you are,
 * set apart by a hairline instead of a bordered card. Progress is a thin line along the foot of the cover, as in the cover layout.
 */
@OptIn(ExperimentalFoundationApi::class)
@Composable
internal fun BookListRow(book: BookSummary, coverUrl: String?, header: String?, onRead: (BookSummary) -> Unit, onCollect: (BookSummary) -> Unit) {
    val fraction = if (book.finished) 1f else book.readingFraction?.toFloat()
    val status = book.readingStatus().takeIf { it == ReadingStatus.OnHold || it == ReadingStatus.Dropped }
    Column {
        Row(
            Modifier.fillMaxWidth()
                .combinedClickable(onClickLabel = "Read ${book.title}", role = Role.Button, onClick = { onRead(book) }, onLongClickLabel = "Add ${book.title} to collection", onLongClick = { onCollect(book) })
                .padding(horizontal = 16.dp, vertical = 8.dp),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(14.dp),
        ) {
            Box(Modifier.size(width = 46.dp, height = 69.dp).clip(androidx.compose.foundation.shape.RoundedCornerShape(6.dp))) {
                PublicationArtwork(coverUrl, header, "Cover of ${book.title}", Modifier.size(width = 46.dp, height = 69.dp))
                if (fraction != null) LinearProgressIndicator(progress = { fraction }, modifier = Modifier.fillMaxWidth().height(3.dp).align(Alignment.BottomCenter))
            }
            Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                Text(book.title, style = MaterialTheme.typography.titleSmall, fontWeight = FontWeight.SemiBold, maxLines = 2, overflow = TextOverflow.Ellipsis)
                val detail = listOfNotNull(
                    book.authors.joinToString().takeIf(String::isNotBlank),
                    fraction?.takeIf { it < 1f }?.let { "${(it * 100).toInt()}%" },
                    "Finished".takeIf { book.finished },
                    status?.label,
                ).joinToString(" · ")
                if (detail.isNotBlank()) Text(detail, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = TextOverflow.Ellipsis)
                if (book.readAlong) ReadAlongLabel()
            }
        }
        HorizontalDivider(Modifier.padding(start = 76.dp), color = MaterialTheme.colorScheme.outline.copy(alpha = .14f))
    }
}
