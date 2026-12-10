package net.kdhmedia.mochil.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import net.kdhmedia.mochil.jellyfin.JellyfinConnection
import net.kdhmedia.mochil.jellyfin.JellyfinSignIn

/**
 * Sources on the sofa: the Jellyfin servers this TV can play from, and the Quick Connect flow that adds one.
 *
 * The phone form takes a password because a phone has a keypad. A TV does not, so the only sign-in offered here is the
 * code: read it off the screen, approve it in a Jellyfin session that is already signed in somewhere else, and this
 * device gets a token of its own. Nothing secret is ever drawn — [JellyfinSignIn.Pairing] carries the public code and
 * the errors carry a sentence, never a token or the pairing secret.
 *
 * The server address is typed in a dialog rather than inline. An inline field that loses focus when the keyboard
 * closes hands focus back to the category list on the left, which re-selects its first row: typing an address used to
 * throw the user out of Sources and into Appearance mid-flow. A dialog owns its own focus, so dismissing it returns
 * focus to the button that opened it.
 */
@Composable
internal fun TvSourcesGroup(
    connections: List<JellyfinConnection>,
    signIn: JellyfinSignIn,
    onQuickConnect: (String) -> Unit,
    onCancelPairing: () -> Unit,
    onRemove: (String) -> Unit,
    onDismissResult: () -> Unit,
) {
    var typingAddress by remember { mutableStateOf(false) }
    val addFocus = remember { FocusRequester() }
    val pairing = signIn as? JellyfinSignIn.Pairing

    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Text(
            "Jellyfin servers hold the films and series this TV plays. Add one here with a pairing code: the TV shows " +
                "a code, you approve it in Jellyfin on your phone, and the server's libraries appear on the rail.",
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )

        connections.forEach { connection ->
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(2.dp)) {
                    Text(
                        connection.name.ifBlank { "Jellyfin" },
                        style = MaterialTheme.typography.titleMedium,
                        fontWeight = FontWeight.SemiBold,
                    )
                    Text(connection.serverUrl, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                TvButton("Remove", { onRemove(connection.id) })
            }
        }

        if (pairing != null) {
            Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("Pairing code", color = MaterialTheme.colorScheme.onSurfaceVariant)
                Text(
                    pairing.code,
                    style = MaterialTheme.typography.displaySmall,
                    fontFamily = FontFamily.Monospace,
                    fontWeight = FontWeight.Bold,
                    letterSpacing = 6.sp,
                )
                Text(
                    if (pairing.reconnecting) {
                        "Waiting for the server to answer again…"
                    } else {
                        "Open Jellyfin on your phone, go to Quick Connect, and enter this code. " +
                            "It expires in ten minutes."
                    },
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
                TvButton("Cancel pairing", onCancelPairing)
            }
        }

        // The button stays mounted in every phase, enabled or not. A button that disappears (or goes disabled) when
        // the request starts drops the focus that was on it, and Android hands that focus to the first focusable in the
        // window — the Appearance row of the category list — which silently moves the user out of Sources mid-flow.
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(12.dp)) {
            TvButton(
                if (pairing == null) "Add a server…" else "Adding a server…",
                { if (pairing == null && signIn !is JellyfinSignIn.Working) typingAddress = true },
                modifier = Modifier.focusRequester(addFocus),
                primary = true,
            )
            if (signIn is JellyfinSignIn.Working) CircularProgressIndicator(Modifier.width(24.dp))
        }

        val notice = when (signIn) {
            is JellyfinSignIn.Failed -> signIn.message to MaterialTheme.colorScheme.error
            is JellyfinSignIn.Done -> "Server added. Its libraries are on the rail now." to MaterialTheme.colorScheme.onSurfaceVariant
            else -> null
        }
        if (notice != null) {
            Row(Modifier.fillMaxWidth().padding(top = 2.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(notice.first, color = notice.second, modifier = Modifier.weight(1f))
                if (signIn is JellyfinSignIn.Done) TvButton("OK", onDismissResult)
            }
        }
    }

    if (typingAddress) {
        TvServerAddressDialog(
            onConfirm = {
                typingAddress = false
                onQuickConnect(it)
            },
            onDismiss = {
                typingAddress = false
                addFocus.requestFocus()
            },
        )
    }
}

/**
 * The one piece of typing a TV sign-in cannot avoid: the server's address. Its own window means its own focus scope,
 * so the d-pad and the on-screen keyboard cannot wander back into the settings list behind it.
 */
@Composable
private fun TvServerAddressDialog(onConfirm: (String) -> Unit, onDismiss: () -> Unit) {
    var address by remember { mutableStateOf("") }
    val fieldFocus = remember { FocusRequester() }
    LaunchedEffect(Unit) { fieldFocus.requestFocus() }
    Dialog(onDismissRequest = onDismiss) {
        Surface(shape = MaterialTheme.shapes.large, tonalElevation = 6.dp) {
            Column(
                Modifier.fillMaxWidth().padding(24.dp),
                verticalArrangement = Arrangement.spacedBy(16.dp),
            ) {
                Text("Add a Jellyfin server", style = MaterialTheme.typography.titleLarge, fontWeight = FontWeight.SemiBold)
                OutlinedTextField(
                    value = address,
                    onValueChange = { address = it },
                    label = { Text("Server address") },
                    placeholder = { Text("https://jellyfin.example.com") },
                    singleLine = true,
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { if (address.isNotBlank()) onConfirm(address.trim()) }),
                    modifier = Modifier.fillMaxWidth().tvFocusBorder().focusRequester(fieldFocus),
                )
                Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    TvButton("Get a pairing code", { onConfirm(address.trim()) }, primary = true, enabled = address.isNotBlank())
                    TvButton("Cancel", onDismiss)
                }
            }
        }
    }
}
