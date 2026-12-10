package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.outlined.Delete
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import net.kdhmedia.mochil.jellyfin.JellyfinConnection
import net.kdhmedia.mochil.jellyfin.JellyfinSignIn
import net.kdhmedia.mochil.jellyfin.JellyfinViewModel

/**
 * The Jellyfin servers this app is signed in to. Sign-in happens here; the libraries those servers expose appear in the
 * rail on their own, next to the Mochil libraries.
 */
@Composable
internal fun JellyfinScreen(onBack: () -> Unit, model: JellyfinViewModel = viewModel()) {
    val connections by model.connections.collectAsStateWithLifecycle()
    val signIn by model.signIn.collectAsStateWithLifecycle()
    var adding by rememberSaveable { mutableStateOf(false) }
    var removalId by rememberSaveable { mutableStateOf<String?>(null) }

    Column(Modifier.fillMaxSize().padding(horizontal = 12.dp, vertical = 8.dp)) {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") }
            Column(Modifier.weight(1f).padding(start = 6.dp)) {
                Text("Jellyfin", style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
                Text(
                    "Movies and shows from a Jellyfin server",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            IconButton(onClick = { adding = true }) { Icon(Icons.Default.Add, "Add Jellyfin server") }
        }

        if (connections.isEmpty()) {
            Text(
                "No Jellyfin server yet. Add one to browse its films and series here — your Mochil server is not involved.",
                Modifier.padding(horizontal = 12.dp, vertical = 24.dp),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        } else {
            LazyColumn(Modifier.fillMaxWidth().padding(top = 8.dp)) {
                items(connections, key = { it.id }) { connection ->
                    JellyfinConnectionRow(
                        connection = connection,
                        droppedLibraries = model.droppedLibraries(connection.id),
                        onRemove = { removalId = connection.id },
                    )
                    HorizontalDivider(Modifier.padding(start = 12.dp), color = MaterialTheme.colorScheme.outlineVariant)
                }
            }
        }
    }

    LaunchedEffect(signIn) {
        if (signIn is JellyfinSignIn.Done) {
            adding = false
            model.consumeSignInResult()
        }
    }
    if (adding) {
        val pairing = signIn as? JellyfinSignIn.Pairing
        if (pairing != null) {
            JellyfinPairingDialog(
                code = pairing.code,
                reconnecting = pairing.reconnecting,
                onCancel = { model.cancelQuickConnect() },
            )
        } else {
            JellyfinConnectionDialog(
                signIn = signIn,
                onDismiss = { adding = false; model.consumeSignInResult() },
                onSignIn = { url, user, password -> model.signIn(url, user, password) },
                onQuickConnect = { url -> model.startQuickConnect(url) },
            )
        }
    }

    removalId?.let { id ->
        val connection = connections.firstOrNull { it.id == id }
        AlertDialog(
            onDismissRequest = { removalId = null },
            title = { Text("Remove ${connection?.name ?: "this server"}?") },
            text = { Text("Its libraries leave the rail. Nothing on the server changes, and you can sign in again later.") },
            confirmButton = { TextButton(onClick = { model.remove(id); removalId = null }) { Text("Remove") } },
            dismissButton = { TextButton(onClick = { removalId = null }) { Text("Keep") } },
        )
    }
}

@Composable
private fun JellyfinConnectionRow(
    connection: JellyfinConnection,
    droppedLibraries: Int,
    onRemove: () -> Unit,
) {
    Row(
        Modifier.fillMaxWidth().padding(horizontal = 12.dp, vertical = 14.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(3.dp)) {
            Text(connection.name, style = MaterialTheme.typography.titleMedium, fontWeight = FontWeight.Medium)
            Text(
                connection.serverUrl,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
            )
            if (droppedLibraries > 0) {
                Text(
                    if (droppedLibraries == 1) "1 library is not supported yet — music and books stay on the server."
                    else "$droppedLibraries libraries are not supported yet — music and books stay on the server.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        IconButton(onClick = onRemove) { Icon(Icons.Outlined.Delete, "Remove ${connection.name}") }
    }
}

@Composable
private fun JellyfinConnectionDialog(
    signIn: JellyfinSignIn,
    onDismiss: () -> Unit,
    onSignIn: (serverUrl: String, username: String, password: String) -> Unit,
    onQuickConnect: (serverUrl: String) -> Unit,
) {
    var serverUrl by rememberSaveable { mutableStateOf("") }
    var username by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    val working = signIn == JellyfinSignIn.Working

    AlertDialog(
        onDismissRequest = { if (!working) onDismiss() },
        title = { Text("Add a Jellyfin server") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                OutlinedTextField(
                    value = serverUrl,
                    onValueChange = { serverUrl = it },
                    label = { Text("Server address") },
                    placeholder = { Text("https://jellyfin.example.com") },
                    singleLine = true,
                    enabled = !working,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = username,
                    onValueChange = { username = it },
                    label = { Text("Username") },
                    singleLine = true,
                    enabled = !working,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = password,
                    onValueChange = { password = it },
                    label = { Text("Password") },
                    singleLine = true,
                    enabled = !working,
                    visualTransformation = PasswordVisualTransformation(),
                    modifier = Modifier.fillMaxWidth(),
                )
                if (signIn is JellyfinSignIn.Failed) {
                    Text(
                        signIn.message,
                        Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                        style = MaterialTheme.typography.bodySmall,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
                TextButton(
                    onClick = { onQuickConnect(serverUrl) },
                    enabled = !working && serverUrl.isNotBlank(),
                    modifier = Modifier.align(Alignment.Start),
                ) {
                    Text("Use Quick Connect")
                }
                Text(
                    "Jellyfin shows a code there; approve it in a session you are already signed in to and this device " +
                        "gets its own key. No password is typed on this screen.",
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        },
        confirmButton = {
            Button(onClick = { onSignIn(serverUrl, username, password) }, enabled = !working) {
                if (working) {
                    CircularProgressIndicator(Modifier.size(18.dp), strokeWidth = 2.dp, color = MaterialTheme.colorScheme.onPrimary)
                } else {
                    Text("Sign in")
                }
            }
        },
        dismissButton = { TextButton(onClick = onDismiss, enabled = !working) { Text("Cancel") } },
    )
}

/**
 * The code, big enough to read across a room, and nothing else: the one thing to do here is approve it in another
 * Jellyfin session, or close this and stop asking.
 *
 * A poll that could not reach the server must not read as a failure here: the code is still good for minutes, and the
 * phone being awake on the other screen is exactly what this wait is for. The line under the code says it is still
 * trying instead, so nobody retypes a code that was never rejected.
 */
@Composable
private fun JellyfinPairingDialog(code: String, reconnecting: Boolean, onCancel: () -> Unit) {
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Quick Connect") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
                Text(
                    "Approve this code in Jellyfin, under Quick Connect:",
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                Text(
                    text = code,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                    style = MaterialTheme.typography.headlineMedium,
                    fontWeight = FontWeight.Bold,
                )
                Text(
                    if (reconnecting) {
                        "Waiting for approval. This phone cannot reach the server right now — still trying, " +
                            "and this code stays good."
                    } else {
                        "Waiting for approval…"
                    },
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        },
        confirmButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}
