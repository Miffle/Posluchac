package com.miffle.posluchac

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.core.content.ContextCompat
import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Computer
import androidx.compose.material.icons.filled.LibraryMusic
import androidx.compose.material.icons.filled.MusicNote
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material.icons.filled.SystemUpdate
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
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
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import coil.compose.AsyncImage
import com.miffle.posluchac.ui.LocalStrings
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.screens.LibraryScreen
import com.miffle.posluchac.ui.screens.LocalNowPlayingSheet
import com.miffle.posluchac.ui.screens.PcScreen
import com.miffle.posluchac.ui.screens.SearchDownloadsScreen
import com.miffle.posluchac.ui.screens.SettingsScreen
import com.miffle.posluchac.ui.stringsFor
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.AccentAmberSoft
import com.miffle.posluchac.ui.theme.AccentText
import com.miffle.posluchac.ui.theme.BgPrimary
import com.miffle.posluchac.ui.theme.BgSecondary
import com.miffle.posluchac.ui.theme.BorderSubtle
import com.miffle.posluchac.ui.theme.PosluchacTheme
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.SurfaceElevated
import com.miffle.posluchac.ui.theme.TextMuted
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary
import java.io.File

class MainActivity : ComponentActivity() {
    private val viewModel: MainViewModel by viewModels()

    private val notificationPermissionLauncher =
        registerForActivityResult(ActivityResultContracts.RequestPermission()) { }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            if (ContextCompat.checkSelfPermission(this, Manifest.permission.POST_NOTIFICATIONS)
                != PackageManager.PERMISSION_GRANTED
            ) {
                notificationPermissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            }
        }
        handleIncomingIntent(intent)
        setContent {
            PosluchacTheme {
                PosluchacApp(viewModel)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        handleIncomingIntent(intent)
    }

    private fun handleIncomingIntent(intent: Intent?) {
        if (intent?.action == Intent.ACTION_VIEW) {
            intent.data?.let { uri ->
                if (uri.scheme.equals("posluchac", ignoreCase = true)) {
                    viewModel.handleShareDeepLink(uri.toString())
                } else {
                    viewModel.playExternalUri(uri)
                }
            }
        }
    }
}

@Composable
private fun PosluchacApp(vm: MainViewModel) {
    // Default screen on launch is Library (index 0)
    var selectedTab by rememberSaveable { mutableIntStateOf(0) }
    val localPlayerState by vm.localPlayerState.collectAsState()
    val showFullPlayer by vm.showFullPlayer.collectAsState()
    val updateInfo by vm.updateInfo.collectAsState()
    val updateProgress by vm.updateDownloadProgress.collectAsState()
    val updateStatus by vm.updateStatusMessage.collectAsState()
    val language by vm.language.collectAsState()
    val s = stringsFor(language)
    val context = LocalContext.current

    CompositionLocalProvider(LocalStrings provides s) {
        LaunchedEffect(updateStatus) {
            if (!updateStatus.isNullOrBlank() && updateInfo == null) {
                Toast.makeText(context, updateStatus, Toast.LENGTH_SHORT).show()
                vm.clearUpdateStatusMessage()
            }
        }

        BackHandler(enabled = !showFullPlayer && selectedTab != 0) {
            selectedTab = 0
        }

        val tabs = listOf(
            s.tabLibrary to Icons.Default.LibraryMusic,
            s.tabSearch to Icons.Default.Search,
            s.tabPc to Icons.Default.Computer,
            s.tabSettings to Icons.Default.Settings
        )

        Scaffold(
            modifier = Modifier.statusBarsPadding(),
            containerColor = BgPrimary,
            bottomBar = {
                Column(modifier = Modifier.background(BgPrimary)) {
                    localPlayerState.currentTrack?.let { track ->
                        val progress = if (localPlayerState.durationMs > 0L) {
                            (localPlayerState.positionMs.toFloat() / localPlayerState.durationMs.toFloat()).coerceIn(0f, 1f)
                        } else {
                            0f
                        }
                        Surface(
                            modifier = Modifier
                                .fillMaxWidth()
                                .padding(horizontal = 10.dp, vertical = 6.dp),
                            shape = RoundedCornerShape(16.dp),
                            color = SurfaceCard,
                            shadowElevation = 8.dp,
                            tonalElevation = 2.dp,
                            border = BorderStroke(1.dp, BorderSubtle)
                        ) {
                            Column(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .clickable { vm.openFullPlayer() }
                            ) {
                                Row(
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .padding(start = 10.dp, end = 6.dp, top = 8.dp, bottom = 7.dp),
                                    verticalAlignment = Alignment.CenterVertically
                                ) {
                                    var miniCoverFailed by remember(track.coverPath) { mutableStateOf(false) }
                                    Box(
                                        modifier = Modifier
                                            .size(44.dp)
                                            .clip(RoundedCornerShape(10.dp))
                                            .background(SurfaceElevated)
                                            .border(0.5.dp, BorderSubtle, RoundedCornerShape(10.dp)),
                                        contentAlignment = Alignment.Center
                                    ) {
                                        if (track.coverPath.isNotBlank() && !miniCoverFailed) {
                                            AsyncImage(
                                                model = File(track.coverPath),
                                                contentDescription = null,
                                                contentScale = ContentScale.Crop,
                                                onError = { miniCoverFailed = true },
                                                modifier = Modifier.fillMaxSize()
                                            )
                                        } else {
                                            Icon(
                                                imageVector = Icons.Default.MusicNote,
                                                contentDescription = null,
                                                tint = TextMuted,
                                                modifier = Modifier.size(20.dp)
                                            )
                                        }
                                    }
                                    Spacer(Modifier.width(12.dp))
                                    Column(modifier = Modifier.weight(1f)) {
                                        Text(
                                            text = track.title,
                                            color = TextPrimary,
                                            fontWeight = FontWeight.SemiBold,
                                            fontSize = 14.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                        Spacer(Modifier.height(1.dp))
                                        Text(
                                            text = track.artist.ifBlank { s.offlinePlayer },
                                            color = TextSecondary,
                                            fontSize = 12.sp,
                                            maxLines = 1,
                                            overflow = TextOverflow.Ellipsis
                                        )
                                    }
                                    Spacer(Modifier.width(4.dp))
                                    IconButton(
                                        onClick = { vm.localPlayer.togglePlayPause() },
                                        modifier = Modifier.size(40.dp)
                                    ) {
                                        Icon(
                                            imageVector = if (localPlayerState.isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                            contentDescription = "Play/Pause",
                                            tint = AccentAmber,
                                            modifier = Modifier.size(26.dp)
                                        )
                                    }
                                    IconButton(
                                        onClick = { vm.localPlayer.next() },
                                        modifier = Modifier.size(40.dp)
                                    ) {
                                        Icon(
                                            imageVector = Icons.Default.SkipNext,
                                            contentDescription = "Next",
                                            tint = TextPrimary,
                                            modifier = Modifier.size(24.dp)
                                        )
                                    }
                                }
                                LinearProgressIndicator(
                                    progress = { progress },
                                    modifier = Modifier
                                        .fillMaxWidth()
                                        .height(2.dp),
                                    color = AccentAmber,
                                    trackColor = Color.Transparent
                                )
                            }
                        }
                    }

                    Box(
                        modifier = Modifier
                            .fillMaxWidth()
                            .height(1.dp)
                            .background(BorderSubtle)
                    )
                    NavigationBar(
                        containerColor = BgSecondary,
                        tonalElevation = 0.dp
                    ) {
                        tabs.forEachIndexed { idx, (label, icon) ->
                            val selected = selectedTab == idx
                            NavigationBarItem(
                                selected = selected,
                                onClick = { selectedTab = idx },
                                icon = {
                                    Icon(
                                        imageVector = icon,
                                        contentDescription = label,
                                        modifier = Modifier.size(22.dp)
                                    )
                                },
                                label = {
                                    Text(
                                        text = label,
                                        fontSize = 10.sp,
                                        fontWeight = if (selected) FontWeight.SemiBold else FontWeight.Medium,
                                        maxLines = 1,
                                        softWrap = false,
                                        overflow = TextOverflow.Ellipsis
                                    )
                                },
                                colors = NavigationBarItemDefaults.colors(
                                    selectedIconColor = AccentAmber,
                                    selectedTextColor = AccentAmber,
                                    unselectedIconColor = TextMuted,
                                    unselectedTextColor = TextMuted,
                                    indicatorColor = AccentAmberSoft
                                )
                            )
                        }
                    }
                }
            }
        ) { innerPadding ->
            Column(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
                when (selectedTab) {
                    0 -> LibraryScreen(vm)
                    1 -> SearchDownloadsScreen(vm)
                    2 -> PcScreen(vm)
                    3 -> SettingsScreen(vm)
                }
            }
        }

        if (showFullPlayer && localPlayerState.currentTrack != null) {
            Box(modifier = Modifier.fillMaxSize()) {
                LocalNowPlayingSheet(vm)
            }
        }

        updateInfo?.takeIf { it.hasUpdate }?.let { info ->
            AlertDialog(
                onDismissRequest = { if (updateProgress == null) vm.dismissUpdate() },
                icon = { Icon(Icons.Default.SystemUpdate, contentDescription = null, tint = AccentAmber) },
                title = { Text(s.updateAvailableTitle(info.latestVersion)) },
                text = {
                    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                        Text(
                            text = s.updateVersionTransition(info.currentVersion, info.latestVersion),
                            color = TextSecondary,
                            fontSize = 13.sp
                        )
                        if (info.releaseNotes.isNotBlank()) {
                            Box(
                                modifier = Modifier
                                    .fillMaxWidth()
                                    .height(140.dp)
                                    .verticalScroll(rememberScrollState())
                            ) {
                                Text(info.releaseNotes, color = TextPrimary, fontSize = 12.sp)
                            }
                        }
                        if (updateProgress != null) {
                            LinearProgressIndicator(
                                progress = { updateProgress!! },
                                modifier = Modifier.fillMaxWidth(),
                                color = AccentAmber
                            )
                        }
                        if (!updateStatus.isNullOrBlank()) {
                            Text(updateStatus!!, color = AccentAmber, fontSize = 12.sp)
                        }
                    }
                },
                confirmButton = {
                    Button(
                        onClick = { vm.downloadAndInstallUpdate() },
                        enabled = updateProgress == null,
                        colors = ButtonDefaults.buttonColors(containerColor = AccentAmber, contentColor = AccentText)
                    ) {
                        Text(if (updateProgress != null) s.downloading else s.updateBtn)
                    }
                },
                dismissButton = {
                    if (updateProgress == null) {
                        TextButton(onClick = { vm.dismissUpdate() }) { Text(s.laterBtn) }
                    }
                }
            )
        }
    }
}
