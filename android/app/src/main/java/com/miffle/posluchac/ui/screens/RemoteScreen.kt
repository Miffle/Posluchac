package com.miffle.posluchac.ui.screens

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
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
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.VolumeUp
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.LinkOff
import androidx.compose.material.icons.filled.Lyrics
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SkipPrevious
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.SliderDefaults
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalSoftwareKeyboardController
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.miffle.posluchac.data.LanClient
import com.miffle.posluchac.ui.Haptics
import com.miffle.posluchac.ui.LocalStrings
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.BgTertiary
import com.miffle.posluchac.ui.theme.DangerRed
import com.miffle.posluchac.ui.theme.SuccessGreen
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.TextMuted
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary

@Composable
fun RemoteScreen(vm: MainViewModel) {
    val s = LocalStrings.current
    val host by vm.host.collectAsState()
    val port by vm.port.collectAsState()
    val pin by vm.pin.collectAsState()
    val discovered by vm.discoveredHosts.collectAsState()
    val isDiscovering by vm.isDiscovering.collectAsState()
    val isConnected by vm.isConnected.collectAsState()
    val error by vm.connectionError.collectAsState()
    val status by vm.remoteStatus.collectAsState()
    val lyrics by vm.remoteLyrics.collectAsState()

    var showLyrics by remember { mutableStateOf(false) }
    var draggingSeek by remember { mutableStateOf<Float?>(null) }
    var draggingVolume by remember { mutableStateOf<Float?>(null) }
    val context = LocalContext.current
    val focusManager = LocalFocusManager.current
    val keyboardController = LocalSoftwareKeyboardController.current
    val dismissKeyboard = {
        focusManager.clearFocus()
        keyboardController?.hide()
    }

    Column(
        modifier = Modifier
            .fillMaxSize()
            .pointerInput(Unit) {
                detectTapGestures(onTap = { dismissKeyboard() })
            }
            .verticalScroll(rememberScrollState())
            .padding(16.dp),
        verticalArrangement = Arrangement.spacedBy(14.dp)
    ) {
        if (isConnected) {
            Row(
                modifier = Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalAlignment = Alignment.CenterVertically
            ) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Icon(Icons.Default.Computer, contentDescription = null, tint = SuccessGreen, modifier = Modifier.size(18.dp))
                    Spacer(Modifier.width(8.dp))
                    Text(
                        text = status.host.ifBlank { host },
                        color = SuccessGreen,
                        fontSize = 15.sp,
                        fontWeight = FontWeight.SemiBold
                    )
                }
                TextButton(onClick = { vm.disconnectPc() }) {
                    Icon(Icons.Default.LinkOff, contentDescription = null, modifier = Modifier.size(16.dp), tint = TextSecondary)
                    Spacer(Modifier.width(4.dp))
                    Text(s.disconnect, color = TextSecondary, fontSize = 13.sp)
                }
            }
        } else {
            Text(s.remoteTitle, color = TextPrimary, fontSize = 22.sp, fontWeight = FontWeight.Bold)

            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(12.dp)
            ) {
                Column(modifier = Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.SpaceBetween,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Text(
                            text = s.pcConnection,
                            color = TextPrimary,
                            fontWeight = FontWeight.SemiBold,
                            fontSize = 15.sp
                        )
                        OutlinedButton(onClick = { dismissKeyboard(); vm.discoverPc() }, enabled = !isDiscovering) {
                            if (isDiscovering) {
                                CircularProgressIndicator(modifier = Modifier.size(16.dp), strokeWidth = 2.dp)
                            } else {
                                Icon(Icons.Default.Search, contentDescription = null, modifier = Modifier.size(16.dp))
                            }
                            Spacer(Modifier.width(6.dp))
                            Text(s.findPc)
                        }
                    }

                    if (discovered.isNotEmpty()) {
                        discovered.forEach { d ->
                            Row(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clip(RoundedCornerShape(8.dp))
                                    .background(BgTertiary)
                                    .clickable { dismissKeyboard(); vm.selectDiscoveredHost(d) }
                                    .padding(10.dp),
                                verticalAlignment = Alignment.CenterVertically
                            ) {
                                Icon(Icons.Default.Computer, contentDescription = null, tint = AccentAmber)
                                Spacer(Modifier.width(10.dp))
                                Column(modifier = Modifier.weight(1f)) {
                                    Text(d.name.ifBlank { "Posluchac PC" }, color = TextPrimary, fontWeight = FontWeight.Medium)
                                    Text("${d.ip}:${d.port} • v${d.version}", color = TextSecondary, fontSize = 12.sp)
                                }
                                Text(s.choose, color = AccentAmber, fontSize = 12.sp, fontWeight = FontWeight.SemiBold)
                            }
                        }
                    }

                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        OutlinedTextField(
                            value = host,
                            onValueChange = { vm.updateConnectionFields(it, port, pin) },
                            label = { Text(s.pcIpLabel) },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(
                                keyboardType = KeyboardType.Uri,
                                imeAction = ImeAction.Next
                            ),
                            modifier = Modifier.weight(1.7f)
                        )
                        OutlinedTextField(
                            value = pin,
                            onValueChange = { vm.updateConnectionFields(host, port, it) },
                            label = { Text(s.pinLabel) },
                            singleLine = true,
                            keyboardOptions = KeyboardOptions(
                                keyboardType = KeyboardType.Number,
                                imeAction = ImeAction.Done
                            ),
                            keyboardActions = KeyboardActions(
                                onDone = {
                                    dismissKeyboard()
                                    vm.connectPc()
                                }
                            ),
                            modifier = Modifier.weight(1f)
                        )
                    }

                    if (!error.isNullOrBlank()) {
                        Text(error!!, color = DangerRed, fontSize = 13.sp)
                    }

                    Button(
                        onClick = {
                            dismissKeyboard()
                            vm.connectPc()
                        },
                        colors = ButtonDefaults.buttonColors(
                            containerColor = AccentAmber,
                            contentColor = AccentText
                        ),
                        modifier = Modifier.fillMaxWidth()
                    ) {
                        Text(s.connectBtn)
                    }
                }
            }
        }

        if (isConnected) {
            val track = status.track
            Card(
                colors = CardDefaults.cardColors(containerColor = SurfaceCard),
                shape = RoundedCornerShape(14.dp)
            ) {
                Column(
                    modifier = Modifier.padding(16.dp),
                    horizontalAlignment = Alignment.CenterHorizontally,
                    verticalArrangement = Arrangement.spacedBy(12.dp)
                ) {
                    val coverPath = track?.coverPath.orEmpty()
                    Box(
                        modifier = Modifier
                            .size(210.dp)
                            .clip(RoundedCornerShape(12.dp))
                            .background(BgTertiary),
                        contentAlignment = Alignment.Center
                    ) {
                        if (coverPath.isNotBlank()) {
                            AsyncImage(
                                model = LanClient.buildRemoteCoverUrl(host, port, pin, coverPath),
                                contentDescription = "Cover",
                                contentScale = ContentScale.Crop,
                                modifier = Modifier.fillMaxSize()
                            )
                        } else {
                            Icon(Icons.Default.MusicNote, contentDescription = null, tint = TextMuted, modifier = Modifier.size(64.dp))
                        }
                    }

                    Text(
                        text = track?.title?.ifBlank { track.fileName } ?: s.nothingPlaying,
                        color = TextPrimary,
                        fontSize = 18.sp,
                        fontWeight = FontWeight.Bold,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )
                    Text(
                        text = track?.artist?.ifBlank { s.unknownArtist } ?: "Posluchac Desktop",
                        color = TextSecondary,
                        fontSize = 14.sp,
                        maxLines = 1,
                        overflow = TextOverflow.Ellipsis
                    )

                    // Smooth seek slider (local drag state first, async commit on release)
                    val dur = status.durationSec.coerceAtLeast(1.0)
                    val displayedPos = draggingSeek ?: status.positionSec.toFloat().coerceIn(0f, dur.toFloat())
                    Column(modifier = Modifier.fillMaxWidth()) {
                        Slider(
                            value = displayedPos,
                            onValueChange = { draggingSeek = it },
                            onValueChangeFinished = {
                                val target = draggingSeek
                                draggingSeek = null
                                if (target != null) {
                                    vm.remoteSeek(target.toDouble())
                                }
                            },
                            valueRange = 0f..dur.toFloat(),
                            colors = SliderDefaults.colors(thumbColor = AccentAmber, activeTrackColor = AccentAmber)
                        )
                        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
                            Text(formatSec(displayedPos.toDouble()), color = TextSecondary, fontSize = 12.sp)
                            Text(formatSec(status.durationSec), color = TextSecondary, fontSize = 12.sp)
                        }
                    }

                    // Centered primary transport buttons (Prev, Play/Pause, Next)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        horizontalArrangement = Arrangement.Center,
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        IconButton(onClick = { Haptics.click(context); vm.remoteAction("prev") }) {
                            Icon(Icons.Default.SkipPrevious, contentDescription = "Prev", tint = TextPrimary, modifier = Modifier.size(36.dp))
                        }
                        Spacer(Modifier.width(20.dp))
                        IconButton(
                            onClick = { Haptics.click(context); vm.remoteAction("playpause") },
                            modifier = Modifier
                                .size(62.dp)
                                .clip(CircleShape)
                                .background(AccentAmber)
                        ) {
                            Icon(
                                imageVector = if (status.state == "playing") Icons.Default.Pause else Icons.Default.PlayArrow,
                                contentDescription = "Play/Pause",
                                tint = AccentText,
                                modifier = Modifier.size(34.dp)
                            )
                        }
                        Spacer(Modifier.width(20.dp))
                        IconButton(onClick = { Haptics.click(context); vm.remoteAction("next") }) {
                            Icon(Icons.Default.SkipNext, contentDescription = "Next", tint = TextPrimary, modifier = Modifier.size(36.dp))
                        }
                    }

                    // Smooth volume slider + Stop + Lyrics row
                    val displayedVol = draggingVolume ?: status.volume.toFloat().coerceIn(0f, 1f)
                    Row(
                        modifier = Modifier.fillMaxWidth(),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Icon(Icons.AutoMirrored.Filled.VolumeUp, contentDescription = null, tint = TextSecondary)
                        Slider(
                            value = displayedVol,
                            onValueChange = { draggingVolume = it },
                            onValueChangeFinished = {
                                val target = draggingVolume
                                draggingVolume = null
                                if (target != null) {
                                    vm.remoteVolume(target.toDouble())
                                }
                            },
                            modifier = Modifier.weight(1f).padding(horizontal = 8.dp),
                            colors = SliderDefaults.colors(thumbColor = AccentAmber, activeTrackColor = AccentAmber)
                        )
                        IconButton(onClick = {
                            showLyrics = !showLyrics
                            if (showLyrics) vm.loadRemoteLyrics()
                        }) {
                            Icon(
                                Icons.Default.Lyrics,
                                contentDescription = "Lyrics",
                                tint = if (showLyrics) AccentAmber else TextSecondary
                            )
                        }
                    }

                    if (showLyrics) {
                        val text = lyrics?.plainLyrics?.ifBlank { lyrics?.syncedLyrics.orEmpty() }
                            ?: s.lyricsNotFound
                        Box(
                            modifier = Modifier
                                .fillMaxWidth()
                                .clip(RoundedCornerShape(8.dp))
                                .background(BgTertiary)
                                .padding(12.dp)
                        ) {
                            Text(text, color = TextSecondary, fontSize = 13.sp, lineHeight = 20.sp)
                        }
                    }
                }
            }
        }
    }
}

private fun formatSec(sec: Double): String {
    val total = sec.toInt().coerceAtLeast(0)
    return "%d:%02d".format(total / 60, total % 60)
}
