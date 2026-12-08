package com.miffle.posluchac.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.OpenInNew
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Language
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Source
import androidx.compose.material.icons.filled.Storage
import androidx.compose.material.icons.filled.SystemUpdate
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miffle.posluchac.data.AppUpdater
import com.miffle.posluchac.ui.AppLanguage
import com.miffle.posluchac.ui.LocalStrings
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.BgTertiary
import com.miffle.posluchac.ui.theme.DangerRed
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.SurfaceElevated
import com.miffle.posluchac.ui.theme.TextMuted
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary

@Composable
fun SettingsScreen(vm: MainViewModel) {
    val s = LocalStrings.current
    val context = LocalContext.current
    val currentLanguage by vm.language.collectAsState()
    val customFolderUri by vm.customFolderUri.collectAsState()
    val isIndexing by vm.isIndexingLibrary.collectAsState()
    val betaUpdatesEnabled by vm.betaUpdatesEnabled.collectAsState()
    val isCheckingUpdate by vm.isCheckingUpdate.collectAsState()
    val sources by vm.sources.collectAsState()
    val isSyncingSources by vm.isSyncingSources.collectAsState()
    val sourceError by vm.sourceError.collectAsState()
    val cacheStats by vm.cacheStats.collectAsState()
    val isClearingCache by vm.isClearingCache.collectAsState()
    var newSourceUrl by remember { mutableStateOf("") }
    val appVersion = remember { AppUpdater.getCurrentVersion(context) }

    LaunchedEffect(Unit) {
        vm.refreshSources()
        vm.refreshCacheStats()
    }

    val folderPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocumentTree()
    ) { uri: Uri? ->
        if (uri != null) {
            vm.setCustomMusicFolder(uri)
        }
    }

    val folderLabel = customFolderUri?.let {
        Uri.decode(it).substringAfterLast(':').ifBlank { it }
    } ?: s.defaultFolderName

    Column(
        modifier = Modifier
            .fillMaxSize()
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        Column(verticalArrangement = Arrangement.spacedBy(2.dp)) {
            Text(s.settingsTitle, color = TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
            Text(s.settingsSubtitle, color = TextSecondary, fontSize = 13.sp)
        }

        // 1. Language Section
        Card(
            colors = CardDefaults.cardColors(containerColor = SurfaceCard),
            shape = RoundedCornerShape(14.dp)
        ) {
            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Icon(Icons.Default.Language, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(20.dp))
                    Text(s.languageSectionTitle, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                }
                Text(s.languageSectionDesc, color = TextSecondary, fontSize = 12.5.sp)

                Row(horizontalArrangement = Arrangement.spacedBy(10.dp), modifier = Modifier.fillMaxWidth()) {
                    listOf(
                        AppLanguage.RU to s.languageRu,
                        AppLanguage.EN to s.languageEn
                    ).forEach { (lang, label) ->
                        val selected = currentLanguage == lang
                        Row(
                            modifier = Modifier
                                .weight(1f)
                                .clip(RoundedCornerShape(10.dp))
                                .background(if (selected) AccentAmber.copy(alpha = 0.16f) else BgTertiary)
                                .border(
                                    width = 1.dp,
                                    color = if (selected) AccentAmber else Color.Transparent,
                                    shape = RoundedCornerShape(10.dp)
                                )
                                .clickable { vm.setLanguage(lang) }
                                .padding(horizontal = 12.dp, vertical = 12.dp),
                            verticalAlignment = Alignment.CenterVertically,
                            horizontalArrangement = Arrangement.SpaceBetween
                        ) {
                            Text(
                                text = label,
                                color = if (selected) AccentAmber else TextPrimary,
                                fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                fontSize = 14.sp
                            )
                            if (selected) {
                                Icon(Icons.Default.Check, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(18.dp))
                            }
                        }
                    }
                }
            }
        }

        // 2. Folder & Library Section
        Card(
            colors = CardDefaults.cardColors(containerColor = SurfaceCard),
            shape = RoundedCornerShape(14.dp)
        ) {
            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Icon(Icons.Default.FolderOpen, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(20.dp))
                    Text(s.folderSectionTitle, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                }
                Text(s.folderSectionDesc, color = TextSecondary, fontSize = 12.5.sp)
                Text(
                    text = s.currentFolderLabel(folderLabel),
                    color = TextPrimary,
                    fontSize = 13.sp,
                    fontWeight = FontWeight.Medium,
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(8.dp))
                        .background(SurfaceElevated)
                        .padding(10.dp)
                )

                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(8.dp),
                    verticalAlignment = Alignment.CenterVertically
                ) {
                    Button(
                        onClick = { folderPickerLauncher.launch(null) },
                        colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText),
                        modifier = Modifier.weight(1f)
                    ) {
                        Icon(Icons.Default.FolderOpen, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(s.chooseFolderBtn, maxLines = 1)
                    }

                    OutlinedButton(
                        onClick = { vm.refreshLocalLibrary() },
                        enabled = !isIndexing,
                        modifier = Modifier.weight(1f)
                    ) {
                        if (isIndexing) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = AccentAmber)
                            Spacer(Modifier.width(6.dp))
                            Text(s.rescanningLibrary, maxLines = 1)
                        } else {
                            Icon(Icons.Default.Refresh, contentDescription = null, modifier = Modifier.size(18.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(s.rescanLibraryBtn, maxLines = 1)
                        }
                    }
                }

                if (customFolderUri != null) {
                    TextButton(
                        onClick = { vm.setCustomMusicFolder(null) },
                        modifier = Modifier.align(Alignment.End)
                    ) {
                        Text(s.reset, color = AccentAmber)
                    }
                }
            }
        }

        // 3. JSON Search Sources Section
        if (vm.goCoreAvailable) {
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(14.dp)
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Icon(Icons.Default.Source, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(20.dp))
                            Text(s.sourcesSectionTitle, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                        }
                        TextButton(
                            onClick = { vm.syncSources() },
                            enabled = !isSyncingSources && sources.isNotEmpty()
                        ) {
                            if (isSyncingSources) {
                                CircularProgressIndicator(modifier = Modifier.size(14.dp), strokeWidth = 2.dp, color = AccentAmber)
                            } else {
                                Icon(Icons.Default.Refresh, contentDescription = null, modifier = Modifier.size(16.dp), tint = AccentAmber)
                            }
                            Spacer(Modifier.width(4.dp))
                            Text(s.syncAllBtn, color = AccentAmber, fontSize = 12.sp)
                        }
                    }
                    Text(s.sourcesSectionDesc, color = TextSecondary, fontSize = 12.5.sp)

                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        OutlinedTextField(
                            value = newSourceUrl,
                            onValueChange = { newSourceUrl = it },
                            label = { Text(s.sourceUrlLabel, fontSize = 12.sp) },
                            singleLine = true,
                            modifier = Modifier.weight(1f)
                        )
                        Button(
                            onClick = {
                                val url = newSourceUrl.trim()
                                if (url.isNotBlank()) {
                                    vm.addSource(url)
                                    newSourceUrl = ""
                                }
                            },
                            enabled = !isSyncingSources && newSourceUrl.isNotBlank(),
                            colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                        ) {
                            Icon(Icons.Default.Add, contentDescription = s.add, modifier = Modifier.size(18.dp))
                        }
                    }

                    if (!sourceError.isNullOrBlank()) {
                        Text(sourceError!!, color = DangerRed, fontSize = 12.sp)
                    }

                    if (sources.isEmpty()) {
                        Text(s.noSourcesText, color = TextMuted, fontSize = 13.sp)
                    } else {
                        Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                            sources.forEach { src ->
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .clip(RoundedCornerShape(10.dp))
                                        .background(BgTertiary)
                                        .padding(start = 12.dp, top = 8.dp, bottom = 8.dp, end = 4.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            "${src.name} (${s.releasesCount(src.itemCount)})",
                                            color = TextPrimary,
                                            fontSize = 13.5.sp,
                                            fontWeight = FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        Text(
                                            src.url,
                                            color = TextMuted,
                                            fontSize = 11.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    IconButton(
                                        onClick = { vm.deleteSource(src.id) },
                                        modifier = Modifier.size(34.dp)
                                    ) {
                                        Icon(Icons.Default.Delete, contentDescription = s.delete, tint = DangerRed, modifier = Modifier.size(18.dp))
                                    }
                                }
                            }
                        }
                    }
                }
            }

            // 4. Torrent Cache Section
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(14.dp)
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        Icon(Icons.Default.Storage, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(20.dp))
                        Text(s.cacheSectionTitle, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                    }
                    Text(s.cacheSectionDesc, color = TextSecondary, fontSize = 12.5.sp)
                    Text(
                        text = s.cacheCurrentLabel(formatCacheSize(cacheStats.sizeBytes)),
                        color = TextPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium
                    )

                    val presets = listOf(
                        0 to s.cacheUnlimited,
                        256 to "256 MB",
                        512 to "512 MB",
                        1024 to "1 GB",
                        2048 to "2 GB"
                    )
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .horizontalScroll(rememberScrollState()),
                        horizontalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        presets.forEach { (limitMb, label) ->
                            FilterChip(
                                selected = cacheStats.limitMB == limitMb,
                                onClick = { vm.setCacheLimitMB(limitMb) },
                                label = { Text(label, fontSize = 12.sp) },
                                colors = FilterChipDefaults.filterChipColors(
                                    selectedContainerColor = AccentAmber,
                                    selectedLabelColor = AccentText,
                                    containerColor = BgTertiary,
                                    labelColor = TextSecondary
                                )
                            )
                        }
                    }

                    OutlinedButton(
                        onClick = { vm.clearTorrentCache() },
                        enabled = !isClearingCache,
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        if (isClearingCache) {
                            CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = AccentAmber)
                        } else {
                            Icon(Icons.Default.Delete, contentDescription = null, modifier = Modifier.size(16.dp))
                            Spacer(Modifier.width(6.dp))
                            Text(s.cacheClearBtn)
                        }
                    }
                }
            }
        }

        // 5. Updates & About Section
        Card(
            colors = CardDefaults.cardColors(containerColor = SurfaceCard),
            shape = RoundedCornerShape(14.dp)
        ) {
            Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    Icon(Icons.Default.SystemUpdate, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(20.dp))
                    Text(s.updatesSectionTitle, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                }

                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text(s.versionLabel, color = TextSecondary, fontSize = 13.sp)
                    Text("v$appVersion", color = TextPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                }
                Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                    Text(s.developerLabel, color = TextSecondary, fontSize = 13.sp)
                    Text("Miffle", color = TextPrimary, fontSize = 13.sp, fontWeight = FontWeight.Medium)
                }

                Row(
                    modifier = Modifier
                        .fillMaxWidth()
                        .clip(RoundedCornerShape(10.dp))
                        .background(BgTertiary)
                        .clickable { vm.setBetaUpdatesEnabled(!betaUpdatesEnabled) }
                        .padding(horizontal = 12.dp, vertical = 10.dp),
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.SpaceBetween
                ) {
                    Column(modifier = Modifier.weight(1f).padding(end = 8.dp)) {
                        Text(s.betaUpdatesToggle, color = TextPrimary, fontSize = 13.5.sp, fontWeight = FontWeight.Medium)
                        Text(s.betaUpdatesDesc, color = TextMuted, fontSize = 11.5.sp)
                    }
                    Switch(
                        checked = betaUpdatesEnabled,
                        onCheckedChange = { vm.setBetaUpdatesEnabled(it) },
                        colors = SwitchDefaults.colors(
                            checkedThumbColor = AccentText,
                            checkedTrackColor = AccentAmber
                        )
                    )
                }

                Button(
                    onClick = { vm.checkForUpdates(manual = true) },
                    enabled = !isCheckingUpdate,
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText),
                    modifier = Modifier.fillMaxWidth()
                ) {
                    if (isCheckingUpdate) {
                        CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp, color = AccentText)
                        Spacer(Modifier.width(8.dp))
                        Text(s.checkingUpdatesBtn)
                    } else {
                        Icon(Icons.Default.SystemUpdate, contentDescription = null, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(6.dp))
                        Text(s.checkUpdatesBtn)
                    }
                }

                OutlinedButton(
                    onClick = {
                        runCatching {
                            val intent = Intent(Intent.ACTION_VIEW, Uri.parse("https://github.com/Miffle/Posluchac"))
                            context.startActivity(intent)
                        }
                    },
                    modifier = Modifier.fillMaxWidth()
                ) {
                    Icon(Icons.AutoMirrored.Filled.OpenInNew, contentDescription = null, modifier = Modifier.size(16.dp))
                    Spacer(Modifier.width(6.dp))
                    Text(s.githubRepoBtn)
                }
            }
        }
    }
}

private fun formatCacheSize(bytes: Long): String {
    if (bytes <= 0L) return "0 MB"
    if (bytes < 1024L * 1024L) return "${bytes / 1024L} KB"
    if (bytes < 1024L * 1024L * 1024L) return "%.1f MB".format(bytes / (1024.0 * 1024.0))
    return "%.2f GB".format(bytes / (1024.0 * 1024.0 * 1024.0))
}
