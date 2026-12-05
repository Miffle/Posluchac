package com.miffle.posluchac.ui.screens

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Download
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Source
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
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
import com.miffle.posluchac.ui.theme.DangerRed
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary

@Composable
fun SearchDownloadsScreen(vm: MainViewModel) {
    val results by vm.searchResults.collectAsState()
    val isSearching by vm.isSearching.collectAsState()
    val isInspecting by vm.isInspectingTorrent.collectAsState()
    val sources by vm.sources.collectAsState()
    val pending by vm.pendingTorrent.collectAsState()
    val downloads by vm.downloads.collectAsState()
    val wifiWarning by vm.wifiWarningPending.collectAsState()

    var query by remember { mutableStateOf("") }
    var showSourcesDialog by remember { mutableStateOf(false) }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(12.dp)
    ) {
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text("Поиск и торренты", color = TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
            IconButton(onClick = { showSourcesDialog = true }, enabled = vm.goCoreAvailable) {
                Icon(Icons.Default.Source, contentDescription = "Sources", tint = AccentAmber)
            }
        }

        if (!vm.goCoreAvailable) {
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(12.dp)
            ) {
                Text(
                    text = "Торрент-движок (posluchac.aar) не подключён в этой локальной сборке. Он автоматически собирается через gomobile в GitHub Actions или локально при установленном Android NDK.",
                    color = TextSecondary,
                    fontSize = 13.sp,
                    modifier = Modifier.padding(14.dp)
                )
            }
        }

        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(
                value = query,
                onValueChange = { query = it },
                label = { Text("Артист или альбом") },
                singleLine = true,
                modifier = Modifier.weight(1f),
                enabled = vm.goCoreAvailable
            )
            Button(
                onClick = { vm.searchTorrents(query) },
                enabled = vm.goCoreAvailable && !isSearching,
                colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
            ) {
                if (isSearching) {
                    CircularProgressIndicator(modifier = Modifier.size(18.dp), strokeWidth = 2.dp, color = AccentText)
                } else {
                    Icon(Icons.Default.Search, contentDescription = null)
                }
            }
        }

        if (downloads.isNotEmpty()) {
            Text("Загрузки (только скачивание, без раздачи)", color = TextSecondary, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
            downloads.forEach { d ->
                Card(
                    colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                    shape = RoundedCornerShape(10.dp)
                ) {
                    Column(modifier = Modifier.padding(12.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Text(d.name, color = TextPrimary, fontWeight = FontWeight.Medium, maxLines = 1, overflow = TextOverflow.Ellipsis, modifier = Modifier.weight(1f))
                            IconButton(
                                onClick = { if (d.state == "paused") vm.resumeTorrent(d.infoHash) else vm.pauseTorrent(d.infoHash) },
                                modifier = Modifier.size(32.dp)
                            ) {
                                Icon(
                                    imageVector = if (d.state == "paused") Icons.Default.PlayArrow else Icons.Default.Pause,
                                    contentDescription = "Pause/Resume",
                                    tint = AccentAmber,
                                    modifier = Modifier.size(18.dp)
                                )
                            }
                            IconButton(
                                onClick = { vm.removeTorrent(d.infoHash) },
                                modifier = Modifier.size(32.dp)
                            ) {
                                Icon(Icons.Default.Delete, contentDescription = "Удалить", tint = DangerRed, modifier = Modifier.size(18.dp))
                            }
                        }
                        LinearProgressIndicator(
                            progress = { (d.percentDone / 100.0).toFloat().coerceIn(0f, 1f) },
                            modifier = Modifier.fillMaxWidth(),
                            color = AccentAmber
                        )
                        Text("${"%.1f".format(d.percentDone)}% • ${d.state} • Сиды: ${d.seeders}", color = TextSecondary, fontSize = 12.sp)
                    }
                }
            }
        }

        LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
            items(results) { item ->
                Card(
                    colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                    shape = RoundedCornerShape(10.dp),
                    modifier = Modifier
                        .fillMaxWidth()
                        .clickable { vm.inspectTorrent(item) }
                ) {
                    Row(modifier = Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(item.title, color = TextPrimary, fontWeight = FontWeight.Medium, maxLines = 2, overflow = TextOverflow.Ellipsis)
                            Text("${item.source} • ${item.size} • Сиды: ${item.seeders}", color = TextSecondary, fontSize = 12.sp)
                        }
                        Spacer(Modifier.width(8.dp))
                        Icon(Icons.Default.Download, contentDescription = "Download", tint = AccentAmber)
                    }
                }
            }
        }
    }

    // Loading dialog while fetching torrent metadata/files
    if (isInspecting) {
        AlertDialog(
            onDismissRequest = { vm.cancelInspectTorrent() },
            title = { Text("Получение списка файлов") },
            text = {
                Row(
                    verticalAlignment = Alignment.CenterVertically,
                    horizontalArrangement = Arrangement.spacedBy(14.dp)
                ) {
                    CircularProgressIndicator(color = AccentAmber, modifier = Modifier.size(28.dp))
                    Text("Подключаемся к пирам торрента...", color = TextSecondary, fontSize = 14.sp)
                }
            },
            confirmButton = {},
            dismissButton = {
                TextButton(onClick = { vm.cancelInspectTorrent() }) { Text("Отмена") }
            }
        )
    }

    // File selection dialog
    pending?.let { p ->
        val selectedMap = remember(p.infoHash) {
            mutableStateMapOf<String, Boolean>().apply {
                p.files.forEach { put(it.path, true) }
            }
        }
        AlertDialog(
            onDismissRequest = { vm.dismissPendingTorrent() },
            title = { Text(p.name.ifBlank { "Выбор файлов" }, maxLines = 1, overflow = TextOverflow.Ellipsis) },
            text = {
                if (p.error.isNotBlank()) {
                    Text(p.error, color = DangerRed)
                } else {
                    LazyColumn(modifier = Modifier.height(260.dp)) {
                        items(p.files) { f ->
                            Row(
                                verticalAlignment = Alignment.CenterVertically,
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { selectedMap[f.path] = !(selectedMap[f.path] ?: true) }
                            ) {
                                Checkbox(
                                    checked = selectedMap[f.path] ?: true,
                                    onCheckedChange = { selectedMap[f.path] = it }
                                )
                                Text(f.path.substringAfterLast('/'), fontSize = 13.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                if (p.error.isBlank()) {
                    Button(
                        onClick = {
                            val chosen = selectedMap.filterValues { it }.keys.toList()
                            vm.requestDownloadTorrent(p.infoHash, chosen)
                        },
                        colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                    ) {
                        Text("Скачать")
                    }
                }
            },
            dismissButton = {
                TextButton(onClick = { vm.dismissPendingTorrent() }) { Text("Закрыть") }
            }
        )
    }

    // Wi-Fi warning dialog when downloading over cellular data
    wifiWarning?.let { (infoHash, paths) ->
        AlertDialog(
            onDismissRequest = { vm.cancelWifiWarning() },
            icon = { Icon(Icons.Default.Warning, contentDescription = null, tint = AccentAmber) },
            title = { Text("Нет подключения к Wi-Fi") },
            text = { Text("Вы используете мобильную сеть. Скачивание торрентов может израсходовать большой объём трафика. Продолжить загрузку?") },
            confirmButton = {
                Button(
                    onClick = { vm.confirmDownloadTorrent(infoHash, paths) },
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                ) {
                    Text("Скачать всё равно")
                }
            },
            dismissButton = {
                TextButton(onClick = { vm.cancelWifiWarning() }) { Text("Отмена") }
            }
        )
    }

    // Sources dialog
    if (showSourcesDialog) {
        var newUrl by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showSourcesDialog = false },
            title = { Text("JSON-источники (${sources.size})") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = newUrl,
                        onValueChange = { newUrl = it },
                        label = { Text("URL источника (.json)") },
                        singleLine = true
                    )
                    sources.forEach { s ->
                        Text("• ${s.name} (${s.itemCount})", fontSize = 13.sp, color = TextSecondary)
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.addSource(newUrl)
                        newUrl = ""
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                ) { Text("Добавить") }
            },
            dismissButton = {
                TextButton(onClick = { showSourcesDialog = false }) { Text("Закрыть") }
            }
        )
    }
}
