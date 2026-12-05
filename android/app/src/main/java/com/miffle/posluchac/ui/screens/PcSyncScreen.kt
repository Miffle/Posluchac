package com.miffle.posluchac.ui.screens

import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.SuccessGreen
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary

@Composable
fun PcSyncScreen(vm: MainViewModel) {
    val isConnected by vm.isConnected.collectAsState()
    val playlists by vm.pcPlaylists.collectAsState()
    val pcLibrary by vm.pcLibrary.collectAsState()
    val localLibrary by vm.localLibrary.collectAsState()
    val syncMessage by vm.syncMessage.collectAsState()
    val syncProgress by vm.syncProgress.collectAsState()
    val queuedIds by vm.queuedTrackIds.collectAsState()
    val customFolderUri by vm.customFolderUri.collectAsState()

    val folderPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocumentTree()
    ) { uri: Uri? ->
        if (uri != null) {
            vm.setCustomMusicFolder(uri)
        }
    }

    var subTab by rememberSaveable { mutableIntStateOf(0) } // 0: Playlists, 1: All PC tracks
    var query by rememberSaveable { mutableStateOf("") }

    val downloadedIds = remember(localLibrary.tracks) {
        localLibrary.tracks.map { it.id }.toHashSet()
    }

    val q = query.trim().lowercase()
    val filteredPcTracks = remember(pcLibrary, q) {
        if (q.isBlank()) pcLibrary
        else pcLibrary.filter {
            it.title.lowercase().contains(q) ||
                it.artist.lowercase().contains(q) ||
                it.album.lowercase().contains(q) ||
                it.fileName.lowercase().contains(q)
        }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text("Синк с ПК", color = TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
                val folderLabel = customFolderUri?.let {
                    Uri.decode(it).substringAfterLast(':').ifBlank { it }
                } ?: "Внутренняя память (выберите папку)"
                Text("Папка: $folderLabel", color = TextSecondary, fontSize = 11.5.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            }
            Row {
                IconButton(onClick = { folderPickerLauncher.launch(null) }) {
                    Icon(Icons.Default.FolderOpen, contentDescription = "Выбрать папку", tint = AccentAmber)
                }
                IconButton(
                    onClick = {
                        vm.loadPcPlaylists()
                        vm.loadPcLibrary()
                    },
                    enabled = isConnected
                ) {
                    Icon(Icons.Default.Refresh, contentDescription = "Refresh", tint = AccentAmber)
                }
            }
        }

        if (!isConnected) {
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(12.dp)
            ) {
                Text(
                    text = "Сначала подключитесь к ПК на вкладке «Пульт ПК», чтобы скачивать плейлисты и отдельные треки напрямую по Wi-Fi без торрентов.",
                    color = TextSecondary,
                    fontSize = 14.sp,
                    modifier = Modifier.padding(16.dp)
                )
            }
            return@Column
        }

        if (!syncMessage.isNullOrBlank()) {
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(10.dp)
            ) {
                Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(syncMessage!!, color = TextPrimary, fontSize = 13.sp)
                    if (syncProgress != null) {
                        LinearProgressIndicator(
                            progress = { syncProgress!! },
                            modifier = Modifier.fillMaxWidth(),
                            color = AccentAmber
                        )
                    }
                }
            }
        }

        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            listOf("Плейлисты (${playlists.size})", "Все треки (${pcLibrary.size})").forEachIndexed { idx, label ->
                FilterChip(
                    selected = subTab == idx,
                    onClick = { subTab = idx },
                    label = { Text(label, fontSize = 12.sp) },
                    colors = FilterChipDefaults.filterChipColors(
                        selectedContainerColor = AccentAmber,
                        selectedLabelColor = AccentText,
                        containerColor = SurfaceCard,
                        labelColor = TextSecondary
                    )
                )
            }
        }

        if (subTab == 0) {
            LazyColumn(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                items(playlists, key = { it.id }) { pl ->
                    Card(
                        colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                        shape = RoundedCornerShape(12.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(14.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null, tint = AccentAmber)
                            Spacer(Modifier.width(12.dp))
                            Column(modifier = Modifier.weight(1f)) {
                                Text(pl.name, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 15.sp)
                                Text("${pl.trackCount} треков", color = TextSecondary, fontSize = 12.sp)
                            }
                            Button(
                                onClick = { vm.syncPlaylistFromPc(pl) },
                                enabled = syncProgress == null && pl.trackCount > 0,
                                colors = ButtonDefaults.buttonColors(
                                    containerColor = AccentAmber,
                                    contentColor = AccentText
                                )
                            ) {
                                Icon(Icons.Default.CloudDownload, contentDescription = null)
                                Spacer(Modifier.width(6.dp))
                                Text("Скачать")
                            }
                        }
                    }
                }
            }
        } else {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                placeholder = { Text("Поиск по библиотеке ПК...", fontSize = 13.sp) },
                leadingIcon = { Icon(Icons.Default.Search, contentDescription = null, modifier = Modifier.size(18.dp)) },
                singleLine = true,
                modifier = Modifier.fillMaxWidth()
            )

            LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                items(filteredPcTracks, key = { it.id }) { track ->
                    val trackKey = "pc_${track.id}"
                    val alreadyDownloaded = trackKey in downloadedIds
                    val isQueued = trackKey in queuedIds
                    Card(
                        colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                        shape = RoundedCornerShape(10.dp)
                    ) {
                        Row(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 12.dp, vertical = 10.dp),
                            verticalAlignment = Alignment.CenterVertically
                        ) {
                            Column(modifier = Modifier.weight(1f)) {
                                Text(
                                    track.title.ifBlank { track.fileName },
                                    color = TextPrimary,
                                    fontWeight = FontWeight.Medium,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                                Text(
                                    track.artist.ifBlank { "Неизвестный исполнитель" },
                                    color = TextSecondary,
                                    fontSize = 12.sp,
                                    maxLines = 1,
                                    overflow = TextOverflow.Ellipsis
                                )
                            }
                            if (alreadyDownloaded) {
                                Icon(
                                    Icons.Default.CheckCircle,
                                    contentDescription = "Скачано",
                                    tint = SuccessGreen,
                                    modifier = Modifier.padding(8.dp)
                                )
                            } else if (isQueued) {
                                CircularProgressIndicator(
                                    modifier = Modifier.padding(10.dp).size(20.dp),
                                    strokeWidth = 2.dp,
                                    color = AccentAmber
                                )
                            } else {
                                IconButton(
                                    onClick = { vm.syncTrackFromPc(track) }
                                ) {
                                    Icon(Icons.Default.Download, contentDescription = "Скачать", tint = AccentAmber)
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}
