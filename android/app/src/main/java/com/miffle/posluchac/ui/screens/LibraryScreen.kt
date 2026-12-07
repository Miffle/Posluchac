package com.miffle.posluchac.ui.screens

import android.net.Uri
import android.widget.Toast
import androidx.activity.compose.BackHandler
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.horizontalScroll
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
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
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.automirrored.filled.PlaylistAdd
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Edit
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.FolderOpen
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Person
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SystemUpdate
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.Checkbox
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilterChip
import androidx.compose.material3.FilterChipDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.miffle.posluchac.data.LocalTrack
import com.miffle.posluchac.ui.Haptics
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
import java.io.File

@Composable
fun LibraryScreen(vm: MainViewModel) {
    val library by vm.localLibrary.collectAsState()
    val playerState by vm.localPlayerState.collectAsState()
    val customFolderUri by vm.customFolderUri.collectAsState()
    val isIndexing by vm.isIndexingLibrary.collectAsState()

    var subTab by rememberSaveable { mutableIntStateOf(0) } // 0: All, 1: Artists, 2: Favourites, 3: Playlists
    var searchQuery by rememberSaveable { mutableStateOf("") }
    var selectedArtist by rememberSaveable { mutableStateOf<String?>(null) }
    var showFolderDialog by remember { mutableStateOf(false) }
    var showCreatePlaylistDialog by remember { mutableStateOf(false) }
    var addToPlaylistTrack by remember { mutableStateOf<LocalTrack?>(null) }
    var editingTrack by remember { mutableStateOf<LocalTrack?>(null) }
    var deletingTrack by remember { mutableStateOf<LocalTrack?>(null) }
    val context = LocalContext.current

    val enqueueWithToast: (LocalTrack) -> Unit = { track ->
        val added = vm.addToLocalQueue(track)
        Haptics.queue(context, added)
        Toast.makeText(
            context,
            if (added) "Добавлено в очередь" else "Трек уже в очереди",
            Toast.LENGTH_SHORT
        ).show()
    }

    val toggleFavWithFeedback: (LocalTrack) -> Unit = { track ->
        val willBeFav = !track.isFavourite
        Haptics.favourite(context, willBeFav)
        vm.toggleFavourite(track.id)
        Toast.makeText(
            context,
            if (willBeFav) "Добавлено в избранное" else "Убрано из избранного",
            Toast.LENGTH_SHORT
        ).show()
    }

    val folderPickerLauncher = rememberLauncherForActivityResult(
        contract = ActivityResultContracts.OpenDocumentTree()
    ) { uri: Uri? ->
        if (uri != null) {
            vm.setCustomMusicFolder(uri)
        }
    }

    val q = searchQuery.trim().lowercase()
    val filteredTracks = remember(library.tracks, q) {
        if (q.isBlank()) library.tracks
        else library.tracks.filter {
            it.title.lowercase().contains(q) ||
                it.artist.lowercase().contains(q) ||
                it.album.lowercase().contains(q)
        }
    }

    val favouriteTracks = remember(filteredTracks) {
        filteredTracks.filter { it.isFavourite }
    }

    val artistGroups = remember(filteredTracks) {
        filteredTracks.groupBy { it.artist.ifBlank { "Неизвестный исполнитель" } }
            .toList()
            .sortedBy { it.first.lowercase() }
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(10.dp)
    ) {
        // Header
        Row(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            verticalAlignment = Alignment.CenterVertically
        ) {
            Text("Медиатека", color = TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)
            Row {
                val betaUpdates by vm.betaUpdatesEnabled.collectAsState()
                var showUpdateMenu by remember { mutableStateOf(false) }
                Box {
                    IconButton(onClick = { showUpdateMenu = true }) {
                        Icon(Icons.Default.SystemUpdate, contentDescription = "Обновления", tint = AccentAmber)
                    }
                    DropdownMenu(
                        expanded = showUpdateMenu,
                        onDismissRequest = { showUpdateMenu = false }
                    ) {
                        DropdownMenuItem(
                            text = { Text("Проверить обновления") },
                            onClick = {
                                showUpdateMenu = false
                                vm.checkForUpdates(manual = true)
                            }
                        )
                        DropdownMenuItem(
                            text = { Text("Бета-обновления (Pre-release)") },
                            trailingIcon = {
                                Checkbox(
                                    checked = betaUpdates,
                                    onCheckedChange = null
                                )
                            },
                            onClick = {
                                vm.setBetaUpdatesEnabled(!betaUpdates)
                            }
                        )
                    }
                }
                IconButton(onClick = { showFolderDialog = true }) {
                    Icon(Icons.Default.FolderOpen, contentDescription = "Выбрать папку", tint = AccentAmber)
                }
                IconButton(onClick = { vm.refreshLocalLibrary() }) {
                    Icon(Icons.Default.Refresh, contentDescription = "Обновить", tint = AccentAmber)
                }
            }
        }

        if (isIndexing) {
            Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                Text("Индексация треков и обложек...", color = AccentAmber, fontSize = 13.sp)
                LinearProgressIndicator(
                    modifier = Modifier.fillMaxWidth(),
                    color = AccentAmber
                )
            }
        }

        // Search input
        OutlinedTextField(
            value = searchQuery,
            onValueChange = { searchQuery = it },
            placeholder = { Text("Поиск (трек, артист, альбом)...", fontSize = 13.sp) },
            leadingIcon = { Icon(Icons.Default.Search, contentDescription = null, modifier = Modifier.size(18.dp)) },
            singleLine = true,
            modifier = Modifier.fillMaxWidth()
        )

        // Category pills
        val categories = listOf(
            "Все треки (${filteredTracks.size})",
            "Исполнители (${artistGroups.size})",
            "Избранное (${favouriteTracks.size})",
            "Плейлисты (${library.playlists.size})"
        )
        Row(
            modifier = Modifier
                .fillMaxWidth()
                .horizontalScroll(rememberScrollState()),
            horizontalArrangement = Arrangement.spacedBy(8.dp)
        ) {
            categories.forEachIndexed { idx, label ->
                FilterChip(
                    selected = subTab == idx,
                    onClick = {
                        subTab = idx
                        if (idx != 1) selectedArtist = null
                    },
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

        when (subTab) {
            0 -> {
                TrackListSection(
                    tracks = filteredTracks,
                    currentTrackId = playerState.currentTrack?.id,
                    emptyText = "Пока нет локальных треков. Выберите папку с музыкой (иконка папки сверху) или скачайте плейлист с ПК по Wi-Fi.",
                    onTrackClick = { idx ->
                        val clicked = filteredTracks[idx]
                        if (playerState.currentTrack?.id == clicked.id) {
                            vm.openFullPlayer()
                        } else {
                            vm.playLocalTracks(filteredTracks, idx)
                        }
                    },
                    onToggleFav = { toggleFavWithFeedback(it) },
                    onAddToQueue = enqueueWithToast,
                    onEditTags = { editingTrack = it },
                    onAddToPlaylist = { addToPlaylistTrack = it },
                    onPlayAll = { if (filteredTracks.isNotEmpty()) vm.playLocalTracks(filteredTracks, 0) }
                )
            }

            1 -> {
                val activeArtist = selectedArtist
                if (activeArtist == null) {
                    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(artistGroups, key = { it.first }) { (artist, tracks) ->
                            val albumCount = tracks.map { it.album }.filter { it.isNotBlank() }.distinct().size
                            Card(
                                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { selectedArtist = artist }
                            ) {
                                Row(
                                    modifier = Modifier.padding(12.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Icon(Icons.Default.Person, contentDescription = null, tint = AccentAmber)
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(artist, color = TextPrimary, fontWeight = FontWeight.SemiBold)
                                        Text(
                                            "${tracks.size} треков" + if (albumCount > 0) " • $albumCount альб." else "",
                                            color = TextSecondary,
                                            fontSize = 12.sp
                                        )
                                    }
                                    Icon(Icons.Default.PlayArrow, contentDescription = null, tint = AccentAmber)
                                }
                            }
                        }
                    }
                } else {
                    BackHandler { selectedArtist = null }
                    val artistTracks = artistGroups.find { it.first == activeArtist }?.second.orEmpty()
                    val albumGroups = remember(artistTracks) {
                        artistTracks.groupBy { it.album.ifBlank { "Синглы и отдельные треки" } }
                            .toList()
                            .sortedBy { if (it.first == "Синглы и отдельные треки") 1 else 0 }
                    }
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically,
                        horizontalArrangement = Arrangement.SpaceBetween
                    ) {
                        Row(verticalAlignment = Alignment.CenterVertically, modifier = Modifier.weight(1f)) {
                            IconButton(onClick = { selectedArtist = null }) {
                                Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Назад", tint = TextPrimary)
                            }
                            Text(activeArtist, color = TextPrimary, fontWeight = FontWeight.Bold, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        if (artistTracks.isNotEmpty()) {
                            TextButton(onClick = { vm.playLocalTracks(artistTracks, 0) }) {
                                Text("Слушать всё", color = AccentAmber)
                            }
                        }
                    }
                    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        albumGroups.forEach { (albumName, albumTracks) ->
                            item(key = "album_$albumName") {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(top = 6.dp, bottom = 2.dp),
                                    horizontalArrangement = Arrangement.SpaceBetween,
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(albumName, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 14.sp)
                                        Text("${albumTracks.size} треков", color = TextMuted, fontSize = 12.sp)
                                    }
                                    TextButton(onClick = { vm.playLocalTracks(albumTracks, 0) }) {
                                        Text("Слушать альбом", color = AccentAmber, fontSize = 12.sp)
                                    }
                                }
                            }
                            itemsIndexed(albumTracks, key = { _, t -> "alb_${albumName}_${t.id}" }) { idx, track ->
                                TrackItemCard(
                                    track = track,
                                    isCurrent = playerState.currentTrack?.id == track.id,
                                    onClick = {
                                        if (playerState.currentTrack?.id == track.id) {
                                            vm.openFullPlayer()
                                        } else {
                                            vm.playLocalTracks(albumTracks, idx)
                                        }
                                    },
                                    onToggleFav = { toggleFavWithFeedback(track) },
                                    onAddToQueue = { enqueueWithToast(track) },
                                    onEditTags = { editingTrack = track },
                                    onAddToPlaylist = { addToPlaylistTrack = track }
                                )
                            }
                        }
                    }
                }
            }

            2 -> {
                TrackListSection(
                    tracks = favouriteTracks,
                    currentTrackId = playerState.currentTrack?.id,
                    emptyText = "Избранных треков пока нет. Нажмите на сердечко рядом с песней.",
                    onTrackClick = { idx ->
                        val clicked = favouriteTracks[idx]
                        if (playerState.currentTrack?.id == clicked.id) {
                            vm.openFullPlayer()
                        } else {
                            vm.playLocalTracks(favouriteTracks, idx)
                        }
                    },
                    onToggleFav = { toggleFavWithFeedback(it) },
                    onAddToQueue = enqueueWithToast,
                    onEditTags = { editingTrack = it },
                    onAddToPlaylist = { addToPlaylistTrack = it },
                    onPlayAll = { if (favouriteTracks.isNotEmpty()) vm.playLocalTracks(favouriteTracks, 0) }
                )
            }

            3 -> {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End
                ) {
                    TextButton(onClick = { showCreatePlaylistDialog = true }) {
                        Icon(Icons.Default.Add, contentDescription = null, tint = AccentAmber, modifier = Modifier.size(18.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Новый плейлист", color = AccentAmber)
                    }
                }
                if (library.playlists.isEmpty()) {
                    Card(colors = CardDefaults.cardColors(containerColor = SurfaceCard), shape = RoundedCornerShape(12.dp)) {
                        Text(
                            "Плейлистов пока нет. Создайте новый или скачайте плейлист с ПК.",
                            color = TextSecondary,
                            fontSize = 14.sp,
                            modifier = Modifier.padding(16.dp)
                        )
                    }
                } else {
                    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        items(library.playlists, key = { it.name }) { pl ->
                            Card(
                                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                                shape = RoundedCornerShape(10.dp),
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { vm.playLocalPlaylist(pl) }
                            ) {
                                Row(
                                    modifier = Modifier.padding(12.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null, tint = AccentAmber)
                                    Spacer(Modifier.width(10.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(pl.name, color = TextPrimary, fontWeight = FontWeight.SemiBold)
                                        Text("${pl.trackIds.size} треков", color = TextSecondary, fontSize = 12.sp)
                                    }
                                    Icon(Icons.Default.PlayArrow, contentDescription = "Play", tint = AccentAmber)
                                }
                            }
                        }
                    }
                }
            }
        }
    }

    // Custom Folder Dialog
    if (showFolderDialog) {
        val folderLabel = customFolderUri?.let {
            Uri.decode(it).substringAfterLast(':').ifBlank { it }
        } ?: "Стандартная папка приложения (Music/Posluchac)"

        AlertDialog(
            onDismissRequest = { showFolderDialog = false },
            title = { Text("Папка медиатеки и загрузок") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text(
                        text = "Выбранная папка индексируется автоматически, и новые треки с ПК будут сохраняться в неё.",
                        color = TextSecondary,
                        fontSize = 13.sp
                    )
                    Text(
                        text = "Текущая: $folderLabel",
                        color = TextPrimary,
                        fontSize = 13.sp,
                        fontWeight = FontWeight.Medium
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        showFolderDialog = false
                        folderPickerLauncher.launch(null)
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                ) {
                    Text("Выбрать папку")
                }
            },
            dismissButton = {
                Row {
                    if (customFolderUri != null) {
                        TextButton(onClick = {
                            vm.setCustomMusicFolder(null)
                            showFolderDialog = false
                        }) {
                            Text("Сбросить")
                        }
                    }
                    TextButton(onClick = { showFolderDialog = false }) {
                        Text("Закрыть")
                    }
                }
            }
        )
    }

    // Create Playlist Dialog
    if (showCreatePlaylistDialog) {
        var newName by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { showCreatePlaylistDialog = false },
            title = { Text("Новый плейлист") },
            text = {
                OutlinedTextField(
                    value = newName,
                    onValueChange = { newName = it },
                    label = { Text("Название") },
                    singleLine = true
                )
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.createLocalPlaylist(newName)
                        showCreatePlaylistDialog = false
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                ) { Text("Создать") }
            },
            dismissButton = {
                TextButton(onClick = { showCreatePlaylistDialog = false }) { Text("Отмена") }
            }
        )
    }

    // Add to Playlist Dialog
    addToPlaylistTrack?.let { tr ->
        AlertDialog(
            onDismissRequest = { addToPlaylistTrack = null },
            title = { Text("Добавить в плейлист") },
            text = {
                if (library.playlists.isEmpty()) {
                    Text("Сначала создайте плейлист во вкладке «Плейлисты».", color = TextSecondary)
                } else {
                    Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        library.playlists.forEach { pl ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(SurfaceElevated)
                                    .clickable {
                                        vm.addTrackToLocalPlaylist(pl.name, tr.id)
                                        addToPlaylistTrack = null
                                    }
                                    .padding(12.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null, tint = AccentAmber)
                                Spacer(Modifier.width(10.dp))
                                Text(pl.name, color = TextPrimary)
                            }
                        }
                    }
                }
            },
            confirmButton = {
                TextButton(onClick = { addToPlaylistTrack = null }) { Text("Закрыть") }
            }
        )
    }

    // Edit Metadata Dialog
    editingTrack?.let { tr ->
        var titleInput by remember(tr.id) { mutableStateOf(tr.title) }
        var artistInput by remember(tr.id) { mutableStateOf(tr.artist) }
        var albumInput by remember(tr.id) { mutableStateOf(tr.album) }
        AlertDialog(
            onDismissRequest = { editingTrack = null },
            title = { Text("Редактировать теги") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(
                        value = titleInput,
                        onValueChange = { titleInput = it },
                        label = { Text("Название") },
                        singleLine = true
                    )
                    OutlinedTextField(
                        value = artistInput,
                        onValueChange = { artistInput = it },
                        label = { Text("Исполнитель") },
                        singleLine = true
                    )
                    OutlinedTextField(
                        value = albumInput,
                        onValueChange = { albumInput = it },
                        label = { Text("Альбом") },
                        singleLine = true
                    )
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.updateTrackMetadata(tr.id, titleInput, artistInput, albumInput)
                        editingTrack = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                ) { Text("Сохранить") }
            },
            dismissButton = {
                Row {
                    TextButton(onClick = {
                        deletingTrack = tr
                        editingTrack = null
                    }) {
                        Icon(Icons.Default.Delete, contentDescription = null, tint = DangerRed, modifier = Modifier.size(16.dp))
                        Spacer(Modifier.width(4.dp))
                        Text("Удалить", color = DangerRed)
                    }
                    TextButton(onClick = { editingTrack = null }) { Text("Отмена") }
                }
            }
        )
    }

    // Delete Track Confirmation Dialog
    deletingTrack?.let { tr ->
        var deleteFile by remember(tr.id) { mutableStateOf(true) }
        AlertDialog(
            onDismissRequest = { deletingTrack = null },
            title = { Text("Удаление трека") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Text("Удалить «${tr.title}»?", color = TextPrimary)
                    Row(
                        verticalAlignment = Alignment.CenterVertically,
                        modifier = Modifier
                            .fillMaxWidth()
                            .clickable { deleteFile = !deleteFile }
                    ) {
                        Checkbox(checked = deleteFile, onCheckedChange = { deleteFile = it })
                        Text("Также удалить файл с устройства", color = TextSecondary, fontSize = 13.sp)
                    }
                }
            },
            confirmButton = {
                Button(
                    onClick = {
                        vm.deleteLocalTrack(tr.id, deleteFile)
                        deletingTrack = null
                    },
                    colors = ButtonDefaults.buttonColors(containerColor = DangerRed, contentColor = TextPrimary)
                ) { Text("Удалить") }
            },
            dismissButton = {
                TextButton(onClick = { deletingTrack = null }) { Text("Отмена") }
            }
        )
    }
}

@Composable
private fun TrackListSection(
    tracks: List<LocalTrack>,
    currentTrackId: String?,
    emptyText: String,
    onTrackClick: (Int) -> Unit,
    onToggleFav: (LocalTrack) -> Unit,
    onAddToQueue: (LocalTrack) -> Unit,
    onEditTags: (LocalTrack) -> Unit,
    onAddToPlaylist: (LocalTrack) -> Unit,
    onPlayAll: (() -> Unit)?
) {
    if (tracks.isEmpty()) {
        Card(
            colors = CardDefaults.cardColors(containerColor = SurfaceCard),
            shape = RoundedCornerShape(12.dp)
        ) {
            Text(emptyText, color = TextSecondary, fontSize = 14.sp, modifier = Modifier.padding(16.dp))
        }
        return
    }

    LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        if (onPlayAll != null) {
            item {
                Row(
                    modifier = Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.End
                ) {
                    TextButton(onClick = onPlayAll) {
                        Icon(Icons.Default.PlayArrow, contentDescription = null, tint = AccentAmber)
                        Spacer(Modifier.width(4.dp))
                        Text("Слушать всё", color = AccentAmber)
                    }
                }
            }
        }
        itemsIndexed(tracks, key = { _, t -> t.id }) { idx, track ->
            TrackItemCard(
                track = track,
                isCurrent = currentTrackId == track.id,
                onClick = { onTrackClick(idx) },
                onToggleFav = { onToggleFav(track) },
                onAddToQueue = { onAddToQueue(track) },
                onEditTags = { onEditTags(track) },
                onAddToPlaylist = { onAddToPlaylist(track) }
            )
        }
    }
}

@Composable
private fun TrackItemCard(
    track: LocalTrack,
    isCurrent: Boolean,
    onClick: () -> Unit,
    onToggleFav: () -> Unit,
    onAddToQueue: () -> Unit,
    onEditTags: () -> Unit,
    onAddToPlaylist: () -> Unit
) {
    val context = LocalContext.current
    val dismissState = rememberSwipeToDismissBoxState(
        positionalThreshold = { totalDistance -> totalDistance * 0.10f },
        confirmValueChange = { value ->
            when (value) {
                SwipeToDismissBoxValue.StartToEnd -> onAddToQueue()
                SwipeToDismissBoxValue.EndToStart -> onToggleFav()
                SwipeToDismissBoxValue.Settled -> {}
            }
            false // Snap back without removing row
        }
    )

    var prevTarget by remember { mutableStateOf(SwipeToDismissBoxValue.Settled) }
    LaunchedEffect(dismissState.targetValue) {
        val currentTarget = dismissState.targetValue
        if (currentTarget != SwipeToDismissBoxValue.Settled && prevTarget == SwipeToDismissBoxValue.Settled) {
            Haptics.threshold(context)
        }
        prevTarget = currentTarget
    }

    SwipeToDismissBox(
        state = dismissState,
        backgroundContent = {
            val dir = dismissState.dismissDirection
            val bgColor = when (dir) {
                SwipeToDismissBoxValue.StartToEnd -> AccentAmber.copy(alpha = 0.22f)
                SwipeToDismissBoxValue.EndToStart -> DangerRed.copy(alpha = 0.22f)
                SwipeToDismissBoxValue.Settled -> BgTertiary
            }
            Box(
                modifier = Modifier
                    .fillMaxSize()
                    .clip(RoundedCornerShape(10.dp))
                    .background(bgColor)
                    .padding(horizontal = 18.dp),
                contentAlignment = if (dir == SwipeToDismissBoxValue.StartToEnd) {
                    Alignment.CenterStart
                } else {
                    Alignment.CenterEnd
                }
            ) {
                if (dir == SwipeToDismissBoxValue.StartToEnd) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Icon(Icons.AutoMirrored.Filled.QueueMusic, contentDescription = null, tint = AccentAmber)
                        Spacer(Modifier.width(6.dp))
                        Text("В очередь", color = AccentAmber, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                    }
                } else if (dir == SwipeToDismissBoxValue.EndToStart) {
                    val label = if (track.isFavourite) "Убрать из избранного" else "В избранное"
                    val favIcon = if (track.isFavourite) Icons.Default.FavoriteBorder else Icons.Default.Favorite
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(label, color = DangerRed, fontSize = 13.sp, fontWeight = FontWeight.SemiBold)
                        Spacer(Modifier.width(6.dp))
                        Icon(favIcon, contentDescription = null, tint = DangerRed)
                    }
                }
            }
        }
    ) {
        Card(
            colors = CardDefaults.cardColors(containerColor = SurfaceCard),
            shape = RoundedCornerShape(10.dp),
            modifier = Modifier
                .fillMaxWidth()
                .clickable(onClick = onClick)
        ) {
            Row(
                modifier = Modifier.padding(start = 10.dp, top = 8.dp, bottom = 8.dp, end = 4.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Box(
                    modifier = Modifier
                        .size(44.dp)
                        .clip(RoundedCornerShape(8.dp))
                        .background(BgTertiary),
                    contentAlignment = Alignment.Center
                ) {
                    if (track.coverPath.isNotBlank() && File(track.coverPath).exists()) {
                        AsyncImage(
                            model = File(track.coverPath),
                            contentDescription = null,
                            contentScale = ContentScale.Crop,
                            modifier = Modifier.fillMaxSize()
                        )
                    } else {
                        Icon(Icons.Default.MusicNote, contentDescription = null, tint = TextMuted)
                    }
                }
                Spacer(Modifier.width(12.dp))
                Column(modifier = Modifier.weight(1f)) {
                    Text(
                        track.title,
                        color = if (isCurrent) AccentAmber else TextPrimary,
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
                IconButton(onClick = onEditTags, modifier = Modifier.size(34.dp)) {
                    Icon(
                        Icons.Default.Edit,
                        contentDescription = "Редактировать теги",
                        tint = TextMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
                IconButton(onClick = onToggleFav, modifier = Modifier.size(34.dp)) {
                    Icon(
                        imageVector = if (track.isFavourite) Icons.Default.Favorite else Icons.Default.FavoriteBorder,
                        contentDescription = "Избранное",
                        tint = if (track.isFavourite) DangerRed else TextMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
                IconButton(onClick = onAddToPlaylist, modifier = Modifier.size(34.dp)) {
                    Icon(
                        Icons.AutoMirrored.Filled.PlaylistAdd,
                        contentDescription = "В плейлист",
                        tint = TextMuted,
                        modifier = Modifier.size(18.dp)
                    )
                }
            }
        }
    }
}
