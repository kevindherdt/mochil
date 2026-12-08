package net.kdhmedia.mochil.ui

import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.material3.Button
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Surface
import androidx.compose.material3.IconButton
import androidx.compose.material3.Icon
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ColorFilter
import androidx.compose.ui.res.painterResource
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.input.PasswordVisualTransformation
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.ui.text.style.TextAlign
import net.kdhmedia.mochil.ui.kit.MochilCard
import net.kdhmedia.mochil.ui.theme.MochilChrome
import net.kdhmedia.mochil.ui.theme.MochilSpace
import androidx.compose.ui.unit.dp
import net.kdhmedia.mochil.R
import net.kdhmedia.mochil.auth.LoginState
import net.kdhmedia.mochil.ui.theme.LocalReduceMotion

@Composable
fun LoginScreen(
    state: LoginState,
    onServerChange: (String) -> Unit,
    onUsernameChange: (String) -> Unit,
    onPasswordChange: (String) -> Unit,
    onLogin: () -> Unit,
    onBack: (() -> Unit)? = null,
    crashReport: String? = null,
    onDismissCrashReport: () -> Unit = {},
) {
    val context = androidx.compose.ui.platform.LocalContext.current
    Surface(modifier = Modifier.fillMaxSize()) {
        Column(
            modifier = Modifier
                .fillMaxSize()
                .statusBarsPadding()
                .navigationBarsPadding()
                .imePadding()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = MochilSpace.s24, vertical = MochilSpace.s24),
            verticalArrangement = Arrangement.Center,
        ) {
            onBack?.let { back ->
                IconButton(onClick = back, modifier = Modifier.align(Alignment.Start)) {
                    Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back to this device")
                }
            }
            Image(
                painter = painterResource(R.drawable.mochil_mark_monochrome),
                contentDescription = "Mochil",
                colorFilter = ColorFilter.tint(MaterialTheme.colorScheme.primary),
                modifier = Modifier.size(MochilSpace.s48).align(Alignment.CenterHorizontally),
            )
            Spacer(Modifier.height(MochilSpace.s16))
            Text(
                "Connect a Mochil server",
                style = MaterialTheme.typography.headlineMedium,
                modifier = Modifier.align(Alignment.CenterHorizontally),
            )
            Text(
                "Add its libraries to this device. Local media stays available if the server is offline.",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                style = MaterialTheme.typography.bodyMedium,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = MochilSpace.s8, bottom = MochilSpace.s24),
            )
            MochilCard(contentPadding = PaddingValues(MochilSpace.s16)) {
                OutlinedTextField(
                    value = state.serverUrl,
                    onValueChange = onServerChange,
                    label = { Text("Server address") },
                    placeholder = { Text("http://mochil.local:8099") },
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Uri, imeAction = ImeAction.Next),
                    singleLine = true,
                    enabled = !state.loading,
                    modifier = Modifier.fillMaxWidth(),
                )
                OutlinedTextField(
                    value = state.username,
                    onValueChange = onUsernameChange,
                    label = { Text("Username") },
                    keyboardOptions = KeyboardOptions(imeAction = ImeAction.Next),
                    singleLine = true,
                    enabled = !state.loading,
                    modifier = Modifier.fillMaxWidth().padding(top = MochilSpace.s12),
                )
                OutlinedTextField(
                    value = state.password,
                    onValueChange = onPasswordChange,
                    label = { Text("Password") },
                    visualTransformation = PasswordVisualTransformation(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Password, imeAction = ImeAction.Done),
                    keyboardActions = KeyboardActions(onDone = { onLogin() }),
                    singleLine = true,
                    enabled = !state.loading,
                    isError = state.error != null,
                    supportingText = state.error?.let { message -> { Text(message) } },
                    modifier = Modifier.fillMaxWidth().padding(top = MochilSpace.s12),
                )
                Button(
                    onClick = onLogin,
                    enabled = !state.loading,
                    modifier = Modifier.fillMaxWidth().padding(top = MochilSpace.s16).height(MochilChrome.touchMin),
                ) {
                    if (state.loading) {
                        if (LocalReduceMotion.current) CircularProgressIndicator(
                            progress = { 1f },
                            modifier = Modifier.height(MochilChrome.iconRow),
                            strokeWidth = MochilChrome.ring,
                            color = MaterialTheme.colorScheme.onPrimary,
                        ) else CircularProgressIndicator(
                            modifier = Modifier.height(MochilChrome.iconRow),
                            strokeWidth = MochilChrome.ring,
                            color = MaterialTheme.colorScheme.onPrimary,
                        )
                    } else {
                        Text("Sign in")
                    }
                }
            }
            crashReport?.let { report ->
                Surface(
                    color = MaterialTheme.colorScheme.surfaceVariant,
                    shape = MaterialTheme.shapes.medium,
                    modifier = Modifier.fillMaxWidth().padding(top = 12.dp),
                ) {
                    Column(modifier = Modifier.padding(12.dp)) {
                        Text("Mochil closed unexpectedly last time", style = MaterialTheme.typography.titleSmall)
                        Text(
                            "Send this to whoever looks after your server. It names the line that failed.",
                            style = MaterialTheme.typography.bodySmall,
                            color = MaterialTheme.colorScheme.onSurfaceVariant,
                            modifier = Modifier.padding(top = 4.dp),
                        )
                        // Selectable, and shareable: the report is long and nobody is going to retype it.
                        androidx.compose.foundation.text.selection.SelectionContainer {
                            Text(
                                report.lineSequence().take(40).joinToString("\n"),
                                style = MaterialTheme.typography.bodySmall,
                                modifier = Modifier.padding(top = 6.dp).heightIn(max = 220.dp).verticalScroll(rememberScrollState()),
                            )
                        }
                        Row {
                            androidx.compose.material3.TextButton(onClick = { shareReport(context, report) }) { Text("Share") }
                            androidx.compose.material3.TextButton(onClick = onDismissCrashReport) { Text("Dismiss") }
                        }
                    }
                }
            }
            Text(
                "Your password is used only to create this device connection and is not saved.",
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                style = MaterialTheme.typography.bodySmall,
                modifier = Modifier.padding(top = MochilSpace.s16).align(Alignment.Start),
            )
        }
    }
}

private fun shareReport(context: android.content.Context, report: String) {
    val intent = android.content.Intent(android.content.Intent.ACTION_SEND).apply {
        type = "text/plain"
        putExtra(android.content.Intent.EXTRA_SUBJECT, "Mochil crash report")
        putExtra(android.content.Intent.EXTRA_TEXT, report)
    }
    runCatching { context.startActivity(android.content.Intent.createChooser(intent, "Share crash report")) }
}
