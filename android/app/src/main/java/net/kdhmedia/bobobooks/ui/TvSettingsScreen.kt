package net.kdhmedia.bobobooks.ui

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.border
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Button
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Text
import androidx.compose.material3.Switch
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.focusRestorer
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import net.kdhmedia.bobobooks.BuildConfig
import net.kdhmedia.bobobooks.update.AppUpdateState
import net.kdhmedia.bobobooks.ui.theme.AppPalette
import net.kdhmedia.bobobooks.ui.theme.AppThemeMode
import net.kdhmedia.bobobooks.ui.theme.AppThemeSelection
import net.kdhmedia.bobobooks.diagnostics.CrashReportState
import net.kdhmedia.bobobooks.diagnostics.PerformanceDiagnosticsState
import net.kdhmedia.bobobooks.catalogue.ClientDeviceClass
import net.kdhmedia.bobobooks.catalogue.LibrarySummary

@Composable
fun TvSettingsScreen(
    serverUrl: String,
    update: AppUpdateState,
    themeSelection: AppThemeSelection,
    onThemeSelection: (AppThemeSelection) -> Unit,
    crashState: CrashReportState,
    diagnosticsState: PerformanceDiagnosticsState,
    onDiagnosticsEnabled: (Boolean) -> Unit,
    onSendDiagnostics: () -> Unit,
    onClearDiagnostics: () -> Unit,
    onSendCrashReport: () -> Unit,
    onDiscardCrashReport: () -> Unit,
    onBack: () -> Unit,
    onCheckUpdate: () -> Unit,
    onInstallUpdate: () -> Unit,
    onDisconnect: () -> Unit,
    libraries: List<LibrarySummary>,
    visibleLibraryIds: Set<String>,
    deviceClass: ClientDeviceClass,
    onLibraryVisibility: (LibrarySummary, Boolean) -> Unit,
) {
    var confirmDisconnect by remember { mutableStateOf(false) }
    var category by remember { mutableStateOf(TvSettingsCategory.Appearance) }
    val readiness = rememberTvReadinessState()
    val contentScroll = rememberScrollState()
    LaunchedEffect(category) { contentScroll.scrollTo(0) }
    Column(
        Modifier.fillMaxSize().observeTvReadiness(readiness).padding(start = 28.dp, end = 44.dp, top = 16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp),
    ) {
        Row(verticalAlignment = Alignment.CenterVertically) {
            Column(Modifier.padding(start = 10.dp)) {
                Text("Settings", style = MaterialTheme.typography.headlineMedium, fontWeight = FontWeight.SemiBold)
            }
        }
        Row(Modifier.fillMaxWidth().weight(1f), horizontalArrangement = Arrangement.spacedBy(28.dp)) {
        Column(Modifier.width(230.dp)) { TvSettingsCategoryList(category, BuildConfig.SELF_UPDATE_ENABLED) { category = it } }
        Column(
            Modifier.weight(1f).verticalScroll(contentScroll).focusRestorer().focusGroup().padding(end = 12.dp, bottom = 96.dp),
            verticalArrangement = Arrangement.spacedBy(20.dp),
        ) {
        if (category == TvSettingsCategory.Appearance) TvSettingsGroup("Appearance") {
            Text("Theme family", color = MaterialTheme.colorScheme.onSurfaceVariant)
            TvSettingsChoiceRail(
                choices = AppPalette.entries,
                selected = { themeSelection.palette == it },
                label = AppPalette::label,
                key = AppPalette::name,
                onSelect = { onThemeSelection(themeSelection.copy(palette = it)) },
                modifier = Modifier.fillMaxWidth(),
            )
            Text("Brightness", color = MaterialTheme.colorScheme.onSurfaceVariant)
            TvSettingsChoiceRail(
                choices = AppThemeMode.entries,
                selected = { themeSelection.mode == it },
                label = AppThemeMode::label,
                key = AppThemeMode::name,
                onSelect = { onThemeSelection(themeSelection.copy(mode = it)) },
                modifier = Modifier.fillMaxWidth(),
            )
            SubtitleAppearanceSettings(television = true)
        }
        if (category == TvSettingsCategory.Libraries) TvSettingsGroup("Libraries") {
            LibraryVisibilitySettings(libraries, visibleLibraryIds, deviceClass, onLibraryVisibility, television = true)
        }
        if (category == TvSettingsCategory.Playback) TvSettingsGroup("Playback") {
            PlaybackQualitySettings(television = true)
        }
        if (BuildConfig.SELF_UPDATE_ENABLED && category == TvSettingsCategory.Updates) TvSettingsGroup("App update") {
            Text("Installed version ${BuildConfig.VERSION_NAME}", style = MaterialTheme.typography.titleMedium)
            update.message?.let { Text(it, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            update.releaseNotes?.let { notes ->
                (notes.newFeatures + notes.fixes + notes.performance).forEach { Text("• $it", style = MaterialTheme.typography.bodyLarge) }
            }
            Row(horizontalArrangement = Arrangement.spacedBy(16.dp), verticalAlignment = Alignment.CenterVertically) {
                // A disabled button cannot hold focus, which threw the remote back to the menu mid-check; stay focusable and ignore presses instead.
                val installFocus = remember { androidx.compose.ui.focus.FocusRequester() }
                Button(onClick = { if (!update.checking && !update.downloading) onCheckUpdate() }, modifier = Modifier.tvFocusBorder()) { Text(if (update.checking) "Checking…" else "Check for updates") }
                if (update.availableVersion != null) {
                    LaunchedEffect(update.availableVersion) { runCatching { installFocus.requestFocus() } }
                    Button(onClick = { if (!update.downloading) onInstallUpdate() }, modifier = Modifier.focusRequester(installFocus).tvFocusBorder()) { Text(if (update.downloading) "Downloading…" else stringResource(net.kdhmedia.bobobooks.R.string.tv_update_install_action, update.availableVersion)) }
                }
                if (update.checking || update.downloading) CircularProgressIndicator()
            }
            Text(stringResource(net.kdhmedia.bobobooks.R.string.tv_update_install_help), color = MaterialTheme.colorScheme.onSurfaceVariant)
        }
        if (category == TvSettingsCategory.Connection) TvSettingsGroup("Connection") {
            Text(serverUrl, style = MaterialTheme.typography.titleMedium)
            Text("The server address and account stay encrypted on this device.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            OutlinedButton(onClick = { confirmDisconnect = true }, modifier = Modifier.tvFocusBorder()) { Text("Disconnect this TV") }
        }
        if (category == TvSettingsCategory.Connection) TvSettingsGroup("TV readiness") {
            TvReadinessCheck(readiness)
        }
        if (category == TvSettingsCategory.Diagnostics) TvSettingsGroup("Diagnostics") {
            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text("Help improve TV performance", style = MaterialTheme.typography.titleMedium)
                    Text("Collects bounded timings, outcomes, app/device versions, and no credentials, addresses, titles, searches, or media paths.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                Switch(checked = diagnosticsState.enabled, onCheckedChange = onDiagnosticsEnabled, modifier = Modifier.tvFocusBorder())
            }
            Text("${diagnosticsState.pending} ${if (diagnosticsState.pending == 1) "event" else "events"} waiting on this TV", color = MaterialTheme.colorScheme.onSurfaceVariant)
            diagnosticsState.message?.let { Text(it, color = MaterialTheme.colorScheme.onSurfaceVariant) }
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                Button(onClick = onSendDiagnostics, enabled = diagnosticsState.pending > 0 && !diagnosticsState.sending, modifier = Modifier.tvFocusBorder()) { Text(if (diagnosticsState.sending) "Sending…" else "Send performance logs") }
                TextButton(onClick = onClearDiagnostics, enabled = diagnosticsState.pending > 0 && !diagnosticsState.sending, modifier = Modifier.tvFocusBorder()) { Text("Clear") }
            }
            if (crashState.pending || crashState.message != null) {
                Text(crashState.message ?: "A bounded crash report is saved on this TV.", color = MaterialTheme.colorScheme.onSurfaceVariant)
                if (crashState.pending) Row(horizontalArrangement = Arrangement.spacedBy(12.dp)) {
                    Button(onClick = onSendCrashReport, enabled = !crashState.sending, modifier = Modifier.tvFocusBorder()) { Text(if (crashState.sending) "Sending…" else "Send crash report") }
                    TextButton(onClick = onDiscardCrashReport, enabled = !crashState.sending, modifier = Modifier.tvFocusBorder()) { Text("Delete") }
                }
            }
        }
        }
        }
    }
    if (confirmDisconnect) AlertDialog(
        onDismissRequest = { confirmDisconnect = false },
        title = { Text("Disconnect this TV?") },
        text = { Text("This removes the encrypted server connection from this TV. You will need the server address, username, and password to connect again.") },
        confirmButton = {
            Button(onClick = { confirmDisconnect = false; onDisconnect() }, modifier = Modifier.tvFocusBorder()) { Text("Disconnect TV") }
        },
        dismissButton = {
            OutlinedButton(onClick = { confirmDisconnect = false }, modifier = Modifier.tvFocusBorder()) { Text("Keep connected") }
        },
    )
}

@Composable
private fun TvSettingsGroup(title: String, content: @Composable ColumnScope.() -> Unit) {
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(14.dp)) {
        Text(title, style = MaterialTheme.typography.headlineSmall, fontWeight = FontWeight.SemiBold)
        content()
    }
}
