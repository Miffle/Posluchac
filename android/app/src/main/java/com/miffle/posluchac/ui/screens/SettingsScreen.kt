package com.miffle.posluchac.ui.screens

import android.content.Intent
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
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
import androidx.compose.material.icons.filled.Check
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Language
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.SystemUpdate
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Switch
import androidx.compose.material3.SwitchDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miffle.posluchac.data.AppUpdater
import com.miffle.posluchac.ui.AppLanguage
import com.miffle.posluchac.ui.LocalStrings
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.BgTertiary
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
    val appVersion = remember { AppUpdater.getCurrentVersion(context) }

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

        // 3. Updates & About Section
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
