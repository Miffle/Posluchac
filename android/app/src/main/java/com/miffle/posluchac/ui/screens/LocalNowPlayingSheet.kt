package com.miffle.posluchac.ui.screens

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectDragGesturesAfterLongPress
import androidx.compose.foundation.gestures.detectVerticalDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.QueueMusic
import androidx.compose.material.icons.filled.Album
import androidx.compose.material.icons.filled.DragHandle
import androidx.compose.material.icons.filled.Favorite
import androidx.compose.material.icons.filled.FavoriteBorder
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.Lyrics
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Repeat
import androidx.compose.material.icons.filled.RepeatOne
import androidx.compose.material.icons.filled.Shuffle
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.zIndex
import kotlin.math.roundToInt
import androidx.media3.common.Player
import coil.compose.AsyncImage
import com.miffle.posluchac.ui.EnStrings
import com.miffle.posluchac.ui.Haptics
import com.miffle.posluchac.ui.LocalStrings
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentAmberBorder
import com.miffle.posluchac.ui.theme.AccentAmberSoft
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.BgPrimary
import com.miffle.posluchac.ui.theme.BgSecondary
import com.miffle.posluchac.ui.theme.BorderStrong
import com.miffle.posluchac.ui.theme.BorderSubtle
import com.miffle.posluchac.ui.theme.DangerRed
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.SurfaceElevated
import com.miffle.posluchac.ui.theme.TextMuted
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary
import java.io.File

private data class LrcLine(val timeMs: Long, val text: String)

private val lrcRegex = Regex("""\[(\d{2}):(\d{2})(?:\.(\d{2,3}))?\](.*)""")

private fun parseLrc(synced: String): List<LrcLine> {
    if (synced.isBlank()) return emptyList()
    return synced.lines().mapNotNull { raw ->
        val m = lrcRegex.find(raw.trim()) ?: return@mapNotNull null
        val min = m.groupValues[1].toLongOrNull() ?: 0L
        val sec = m.groupValues[2].toLongOrNull() ?: 0L
        val fracStr = m.groupValues[3]
        val msPart = when (fracStr.length) {
            3 -> fracStr.toLongOrNull() ?: 0L
            2 -> (fracStr.toLongOrNull() ?: 0L) * 10L
            else -> 0L
        }
        val text = m.groupValues[4].trim()
        if (text.isEmpty()) return@mapNotNull null
        LrcLine((min * 60L + sec) * 1000L + msPart, text)
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun LocalNowPlayingSheet(vm: MainViewModel) {
    BackHandler { vm.closeFullPlayer() }

    val s = LocalStrings.current
    val playerState by vm.localPlayerState.collectAsState()
    val library by vm.localLibrary.collectAsState()
    val lyrics by vm.localLyrics.collectAsState()
    val isLoadingLyrics by vm.isLoadingLyrics.collectAsState()

    val track = playerState.currentTrack ?: return
    val isFav = library.tracks.find { it.id == track.id }?.isFavourite ?: track.isFavourite
    val context = LocalContext.current

    var draggingPosMs by remember { mutableStateOf<Float?>(null) }
    var showLyrics by remember { mutableStateOf(false) }
    var showQueueSheet by remember { mutableStateOf(false) }
    var dragOffsetY by remember { mutableFloatStateOf(0f) }

    LaunchedEffect(track.id, showLyrics) {
        if (showLyrics) {
            vm.loadLocalLyrics(track)
        }
    }

    val lrcLines = remember(lyrics?.syncedLyrics) {
        parseLrc(lyrics?.syncedLyrics.orEmpty())
    }
    val activeLineIdx = remember(playerState.positionMs, lrcLines) {
        if (lrcLines.isEmpty()) -1
        else lrcLines.indexOfLast { it.timeMs <= playerState.positionMs + 250L }
    }
    val lrcListState = rememberLazyListState()

    LaunchedEffect(activeLineIdx, showLyrics) {
        if (showLyrics && activeLineIdx >= 0 && activeLineIdx < lrcLines.size) {
            lrcListState.animateScrollToItem((activeLineIdx - 2).coerceAtLeast(0))
        }
    }

    val coverLabel = if (s === EnStrings) "Cover" else "Обложка"
    val ambientBrush = remember {
        Brush.verticalGradient(
            colorStops = arrayOf(
                0.0f to Color(0xFF2B2118),
                0.38f to Color(0xFF1B1713),
                0.78f to BgPrimary,
                1.0f to BgPrimary
            )
        )
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .offset { IntOffset(0, dragOffsetY.roundToInt()) }
            .background(ambientBrush)
            .statusBarsPadding()
            .navigationBarsPadding()
            .pointerInput(Unit) {
                detectVerticalDragGestures(
                    onDragEnd = {
                        if (dragOffsetY > 140f) {
                            vm.closeFullPlayer()
                        }
                        dragOffsetY = 0f
                    },
                    onDragCancel = { dragOffsetY = 0f },
                    onVerticalDrag = { _, dragAmount ->
                        val next = (dragOffsetY + dragAmount).coerceAtLeast(0f)
                        dragOffsetY = next
                    }
                )
            }
            .padding(horizontal = 22.dp, vertical = 10.dp),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.SpaceBetween
    ) {
        // Pull handle + Top header
        Column(
            modifier = Modifier.fillMaxWidth(),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            Box(
                modifier = Modifier
                    .padding(top = 2.dp, bottom = 6.dp)
                    .width(38.dp)
                    .height(4.dp)
                    .clip(CircleShape)
                    .background(BorderStrong)
            )
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                IconButton(onClick = { vm.closeFullPlayer() }) {
                    Icon(
                        Icons.Default.KeyboardArrowDown,
                        contentDescription = s.collapseDesc,
                        tint = TextPrimary,
                        modifier = Modifier.size(30.dp)
                    )
                }
                Text(
                    text = s.nowPlaying.uppercase(),
                    color = TextSecondary,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.SemiBold,
                    letterSpacing = 1.2.sp
                )
                IconButton(onClick = {
                    Haptics.favourite(context, !isFav)
                    vm.toggleFavourite(track.id)
                }) {
                    Icon(
                        imageVector = if (isFav) Icons.Default.Favorite else Icons.Default.FavoriteBorder,
                        contentDescription = s.favouritesDesc,
                        tint = if (isFav) DangerRed else TextSecondary
                    )
                }
            }
        }

        // Sleek segmented pill switcher: Cover / Lyrics / Queue
        Surface(
            shape = CircleShape,
            color = BgSecondary.copy(alpha = 0.8f),
            border = BorderStroke(1.dp, BorderSubtle),
            modifier = Modifier.padding(top = 4.dp, bottom = 8.dp)
        ) {
            Row(
                modifier = Modifier.padding(3.dp),
                horizontalArrangement = Arrangement.spacedBy(2.dp),
                verticalAlignment = Alignment.CenterVertically
            ) {
                PlayerModePill(
                    label = coverLabel,
                    icon = Icons.Default.Album,
                    selected = !showLyrics && !showQueueSheet,
                    onClick = { showLyrics = false }
                )
                PlayerModePill(
                    label = s.lyricsDesc,
                    icon = Icons.Default.Lyrics,
                    selected = showLyrics && !showQueueSheet,
                    onClick = { showLyrics = true }
                )
                PlayerModePill(
                    label = s.queueDesc,
                    icon = Icons.AutoMirrored.Filled.QueueMusic,
                    selected = showQueueSheet,
                    onClick = { showQueueSheet = true }
                )
            }
        }

        // Cover Art OR Dynamic Karaoke Lyrics in the same area
        Box(
            modifier = Modifier
                .fillMaxWidth()
                .weight(1f)
                .padding(vertical = 10.dp),
            contentAlignment = Alignment.Center
        ) {
            if (!showLyrics) {
                val artShape = RoundedCornerShape(20.dp)
                Box(
                    modifier = Modifier
                        .fillMaxWidth()
                        .aspectRatio(1f)
                        .shadow(
                            elevation = 24.dp,
                            shape = artShape,
                            ambientColor = Color.Black.copy(alpha = 0.7f),
                            spotColor = Color(0xFF000000).copy(alpha = 0.75f)
                        )
                        .clip(artShape)
                        .background(SurfaceCard)
                        .border(1.dp, BorderSubtle, artShape),
                    contentAlignment = Alignment.Center
                ) {
                    var coverFailed by remember(track.coverPath) { mutableStateOf(false) }
                    if (track.coverPath.isNotBlank() && !coverFailed) {
                        AsyncImage(
                            model = File(track.coverPath),
                            contentDescription = "Cover",
                            contentScale = ContentScale.Crop,
                            onError = { coverFailed = true },
                            modifier = Modifier.fillMaxSize()
                        )
                    } else {
                        Box(
                            modifier = Modifier
                                .fillMaxSize()
                                .background(
                                    Brush.linearGradient(
                                        listOf(SurfaceElevated, SurfaceCard, BgSecondary)
                                    )
                                ),
                            contentAlignment = Alignment.Center
                        ) {
                            Icon(
                                Icons.Default.MusicNote,
                                contentDescription = null,
                                tint = AccentAmber.copy(alpha = 0.55f),
                                modifier = Modifier.size(92.dp)
                            )
                        }
                    }
                }
            } else {
                Box(
                    modifier = Modifier
                        .fillMaxSize()
                        .clip(RoundedCornerShape(20.dp))
                        .background(BgSecondary.copy(alpha = 0.75f))
                        .border(1.dp, BorderSubtle, RoundedCornerShape(20.dp)),
                    contentAlignment = Alignment.Center
                ) {
                    when {
                        isLoadingLyrics -> {
                            Column(
                                horizontalAlignment = Alignment.CenterHorizontally,
                                verticalArrangement = Arrangement.spacedBy(10.dp)
                            ) {
                                CircularProgressIndicator(color = AccentAmber, modifier = Modifier.size(28.dp))
                                Text(s.lyricsSearching, color = TextSecondary, fontSize = 13.sp)
                            }
                        }
                        lrcLines.isNotEmpty() -> {
                            LazyColumn(
                                state = lrcListState,
                                modifier = Modifier
                                    .fillMaxSize()
                                    .padding(horizontal = 16.dp, vertical = 22.dp),
                                verticalArrangement = Arrangement.spacedBy(14.dp),
                                horizontalAlignment = Alignment.CenterHorizontally
                            ) {
                                itemsIndexed(lrcLines) { idx, line ->
                                    val isActive = idx == activeLineIdx
                                    Text(
                                        text = line.text,
                                        color = if (isActive) AccentAmber else TextSecondary.copy(alpha = 0.55f),
                                        fontSize = if (isActive) 20.sp else 15.sp,
                                        fontWeight = if (isActive) FontWeight.Bold else FontWeight.Medium,
                                        textAlign = TextAlign.Center,
                                        lineHeight = if (isActive) 26.sp else 22.sp,
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(if (isActive) AccentAmberSoft.copy(alpha = 0.5f) else Color.Transparent)
                                            .clickable { vm.localPlayer.seekTo(line.timeMs) }
                                            .padding(vertical = 5.dp, horizontal = 8.dp)
                                    )
                                }
                            }
                        }
                        lyrics?.instrumental == true -> {
                            Text(s.instrumentalTrack, color = TextSecondary, fontSize = 15.sp)
                        }
                        !lyrics?.plainLyrics.isNullOrBlank() -> {
                            Column(
                                modifier = Modifier
                                    .fillMaxSize()
                                    .verticalScroll(rememberScrollState())
                                    .padding(20.dp),
                                horizontalAlignment = Alignment.CenterHorizontally
                            ) {
                                Text(
                                    text = lyrics!!.plainLyrics,
                                    color = TextPrimary,
                                    fontSize = 15.sp,
                                    textAlign = TextAlign.Center,
                                    lineHeight = 24.sp
                                )
                            }
                        }
                        else -> {
                            Text(s.lyricsNotFound, color = TextSecondary, fontSize = 15.sp)
                        }
                    }
                }
            }
        }

        // Metadata + Controls block
        Column(
            modifier = Modifier
                .fillMaxWidth()
                .padding(top = 8.dp, bottom = 6.dp),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            Text(
                text = track.title,
                color = TextPrimary,
                fontSize = 22.sp,
                fontWeight = FontWeight.Bold,
                letterSpacing = (-0.3).sp,
                textAlign = TextAlign.Center,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis,
                modifier = Modifier.fillMaxWidth()
            )
            Spacer(Modifier.height(3.dp))
            Text(
                text = track.artist.ifBlank { s.unknownArtist },
                color = TextSecondary,
                fontSize = 15.sp,
                fontWeight = FontWeight.Medium,
                maxLines = 1,
                overflow = TextOverflow.Ellipsis
            )
            if (track.album.isNotBlank()) {
                Spacer(Modifier.height(1.dp))
                Text(
                    text = track.album,
                    color = TextMuted,
                    fontSize = 12.sp,
                    maxLines = 1,
                    overflow = TextOverflow.Ellipsis
                )
            }

            Spacer(Modifier.height(16.dp))

            val durMs = playerState.durationMs.coerceAtLeast(1000L)
            val displayedMs = draggingPosMs ?: playerState.positionMs.toFloat().coerceIn(0f, durMs.toFloat())
            Slider(
                value = displayedMs,
                onValueChange = { draggingPosMs = it },
                onValueChangeFinished = {
                    val target = draggingPosMs
                    draggingPosMs = null
                    if (target != null) {
                        vm.localPlayer.seekTo(target.toLong())
                    }
                },
                valueRange = 0f..durMs.toFloat(),
                colors = SliderDefaults.colors(
                    thumbColor = AccentAmber,
                    activeTrackColor = AccentAmber,
                    inactiveTrackColor = BorderStrong
                ),
                modifier = Modifier.fillMaxWidth()
            )
            Row(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 4.dp),
                horizontalArrangement = Arrangement.SpaceBetween
            ) {
                Text(
                    text = formatMs(displayedMs.toLong()),
                    color = TextSecondary,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium
                )
                Text(
                    text = formatMs(durMs),
                    color = TextSecondary,
                    fontSize = 11.sp,
                    fontWeight = FontWeight.Medium
                )
            }

            Spacer(Modifier.height(14.dp))

            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceEvenly,
                verticalAlignment = Alignment.CenterVertically
            ) {
                IconButton(onClick = { vm.localPlayer.toggleShuffle() }) {
                    Icon(
                        Icons.Default.Shuffle,
                        contentDescription = "Shuffle",
                        tint = if (playerState.shuffleEnabled) AccentAmber else TextMuted,
                        modifier = Modifier.size(22.dp)
                    )
                }
                IconButton(
                    onClick = { Haptics.click(context); vm.localPlayer.previous() },
                    modifier = Modifier.size(48.dp)
                ) {
                    Icon(
                        Icons.Default.SkipPrevious,
                        contentDescription = "Prev",
                        tint = TextPrimary,
                        modifier = Modifier.size(38.dp)
                    )
                }
                Surface(
                    onClick = { Haptics.click(context); vm.localPlayer.togglePlayPause() },
                    shape = CircleShape,
                    color = AccentAmber,
                    shadowElevation = 12.dp,
                    modifier = Modifier.size(68.dp)
                ) {
                    Box(contentAlignment = Alignment.Center) {
                        Icon(
                            imageVector = if (playerState.isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                            contentDescription = "Play/Pause",
                            tint = AccentText,
                            modifier = Modifier.size(36.dp)
                        )
                    }
                }
                IconButton(
                    onClick = { Haptics.click(context); vm.localPlayer.next() },
                    modifier = Modifier.size(48.dp)
                ) {
                    Icon(
                        Icons.Default.SkipNext,
                        contentDescription = "Next",
                        tint = TextPrimary,
                        modifier = Modifier.size(38.dp)
                    )
                }
                IconButton(onClick = { vm.localPlayer.cycleRepeatMode() }) {
                    Icon(
                        imageVector = if (playerState.repeatMode == Player.REPEAT_MODE_ONE) Icons.Default.RepeatOne else Icons.Default.Repeat,
                        contentDescription = "Repeat",
                        tint = if (playerState.repeatMode != Player.REPEAT_MODE_OFF) AccentAmber else TextMuted,
                        modifier = Modifier.size(22.dp)
                    )
                }
            }

            Spacer(Modifier.height(6.dp))
        }
    }

    if (showQueueSheet) {
        ModalBottomSheet(
            onDismissRequest = { showQueueSheet = false },
            containerColor = BgSecondary,
            shape = RoundedCornerShape(topStart = 24.dp, topEnd = 24.dp)
        ) {
            Column(
                modifier = Modifier
                    .fillMaxWidth()
                    .padding(horizontal = 16.dp, vertical = 8.dp),
                verticalArrangement = Arrangement.spacedBy(8.dp)
            ) {
                Text(
                    text = s.queueTitle(playerState.upNextTracks.size),
                    color = TextPrimary,
                    fontSize = 17.sp,
                    fontWeight = FontWeight.Bold
                )
                if (playerState.queueDisplayItems.isEmpty()) {
                    Text(
                        text = s.queueEmpty,
                        color = TextSecondary,
                        fontSize = 13.sp,
                        modifier = Modifier.padding(bottom = 24.dp)
                    )
                } else {
                    var draggedItemId by remember { mutableStateOf<String?>(null) }
                    var activeDragY by remember { mutableFloatStateOf(0f) }
                    var itemHeightPx by remember { mutableFloatStateOf(160f) }
                    val currentQueueItems by rememberUpdatedState(playerState.queueDisplayItems)

                    LazyColumn(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(340.dp)
                            .padding(bottom = 16.dp),
                        verticalArrangement = Arrangement.spacedBy(8.dp)
                    ) {
                        itemsIndexed(playerState.queueDisplayItems, key = { _, e -> e.track.id }) { idx, entry ->
                            val isPlayed = entry.state == "played"
                            val isCurrent = entry.state == "current"
                            val isDragging = draggedItemId == entry.track.id
                            val showGapAbove = draggedItemId != null && !isDragging && !isCurrent &&
                                activeDragY < -itemHeightPx * 0.25f &&
                                currentQueueItems.indexOfFirst { it.track.id == draggedItemId } == idx + 1
                            val showGapBelow = draggedItemId != null && !isDragging && !isCurrent &&
                                activeDragY > itemHeightPx * 0.25f &&
                                currentQueueItems.indexOfFirst { it.track.id == draggedItemId } == idx - 1

                            Column(modifier = Modifier.fillMaxWidth()) {
                                if (showGapAbove) {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(18.dp)
                                            .padding(vertical = 7.dp)
                                            .background(AccentAmber.copy(alpha = 0.65f), RoundedCornerShape(2.dp))
                                    )
                                }
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .zIndex(if (isDragging) 10f else 0f)
                                        .graphicsLayer {
                                            if (isDragging) {
                                                translationY = activeDragY
                                                scaleX = 1.03f
                                                scaleY = 1.03f
                                            }
                                        }
                                        .onGloballyPositioned { coords ->
                                            if (coords.size.height > 0) {
                                                itemHeightPx = coords.size.height.toFloat() + 20f
                                            }
                                        }
                                        .alpha(if (isPlayed && !isDragging) 0.45f else 1f)
                                        .clip(RoundedCornerShape(8.dp))
                                        .background(
                                            when {
                                                isDragging -> SurfaceCard.copy(alpha = 0.95f)
                                                isCurrent -> AccentAmber.copy(alpha = 0.16f)
                                                else -> BgPrimary
                                            }
                                        )
                                        // Key ONLY on track.id so pointerInput is NOT cancelled during swaps!
                                        .pointerInput(entry.track.id) {
                                            if (!isCurrent) {
                                                detectDragGesturesAfterLongPress(
                                                    onDragStart = {
                                                        draggedItemId = entry.track.id
                                                        activeDragY = 0f
                                                        Haptics.threshold(context)
                                                    },
                                                    onDragEnd = {
                                                        draggedItemId = null
                                                        activeDragY = 0f
                                                    },
                                                    onDragCancel = {
                                                        draggedItemId = null
                                                        activeDragY = 0f
                                                    },
                                                    onDrag = { change, dragAmount ->
                                                        change.consume()
                                                        activeDragY += dragAmount.y
                                                        val items = currentQueueItems
                                                        val curIdx = items.indexOfFirst { it.track.id == entry.track.id }
                                                        val stepThreshold = itemHeightPx * 0.65f
                                                        if (curIdx != -1) {
                                                            if (activeDragY > stepThreshold && curIdx < items.lastIndex) {
                                                                val target = items[curIdx + 1]
                                                                if (target.state != "current") {
                                                                    vm.moveQueueTrack(entry.track.id, target.track.id)
                                                                    activeDragY -= itemHeightPx
                                                                    Haptics.threshold(context)
                                                                }
                                                            } else if (activeDragY < -stepThreshold && curIdx > 0) {
                                                                val target = items[curIdx - 1]
                                                                if (target.state != "current") {
                                                                    vm.moveQueueTrack(entry.track.id, target.track.id)
                                                                    activeDragY += itemHeightPx
                                                                    Haptics.threshold(context)
                                                                }
                                                            }
                                                        }
                                                    }
                                                )
                                            }
                                        }
                                        .clickable {
                                            // Keep queue sheet open while switching tracks
                                            vm.jumpToQueueTrack(entry.track)
                                        }
                                        .padding(horizontal = 12.dp, vertical = 10.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    Text(
                                        text = if (isCurrent) "▶" else "${idx + 1}.",
                                        color = if (isCurrent) AccentAmber else TextMuted,
                                        fontSize = 13.sp,
                                        fontWeight = if (isCurrent) FontWeight.Bold else FontWeight.Normal,
                                        modifier = Modifier.padding(end = 10.dp)
                                    )
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            entry.track.title,
                                            color = if (isCurrent) AccentAmber else TextPrimary,
                                            fontSize = 14.sp,
                                            fontWeight = if (isCurrent) FontWeight.Bold else FontWeight.Medium,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        Text(
                                            entry.track.artist.ifBlank { s.unknownArtist },
                                            color = TextSecondary,
                                            fontSize = 12.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    if (!isCurrent) {
                                        Icon(
                                            Icons.Default.DragHandle,
                                            contentDescription = s.dragHandleDesc,
                                            tint = if (isDragging) AccentAmber else TextMuted,
                                            modifier = Modifier.size(18.dp)
                                        )
                                    }
                                }
                                if (showGapBelow) {
                                    Box(
                                        modifier = Modifier
                                            .fillMaxWidth()
                                            .height(18.dp)
                                            .padding(vertical = 7.dp)
                                            .background(AccentAmber.copy(alpha = 0.65f), RoundedCornerShape(2.dp))
                                    )
                                }
                            }
                        }
                    }
                }
            }
        }
    }
}

@Composable
private fun PlayerModePill(
    label: String,
    icon: ImageVector,
    selected: Boolean,
    onClick: () -> Unit
) {
    Row(
        modifier = Modifier
            .clip(CircleShape)
            .background(if (selected) AccentAmberSoft else Color.Transparent)
            .border(
                width = 1.dp,
                color = if (selected) AccentAmberBorder else Color.Transparent,
                shape = CircleShape
            )
            .clickable(onClick = onClick)
            .padding(horizontal = 13.dp, vertical = 7.dp),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(5.dp)
    ) {
        Icon(
            imageVector = icon,
            contentDescription = null,
            tint = if (selected) AccentAmber else TextSecondary,
            modifier = Modifier.size(15.dp)
        )
        Text(
            text = label,
            color = if (selected) AccentAmber else TextSecondary,
            fontSize = 12.sp,
            fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
            maxLines = 1
        )
    }
}

private fun formatMs(ms: Long): String {
    val totalSec = (ms / 1000L).toInt().coerceAtLeast(0)
    return "%d:%02d".format(totalSec / 60, totalSec % 60)
}
