package com.miffle.posluchac

import android.Manifest
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.BackHandler
import androidx.activity.compose.setContent
import androidx.activity.result.contract.ActivityResultContracts
import androidx.activity.viewModels
import androidx.core.content.ContextCompat
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CloudDownload
import androidx.compose.material.icons.filled.LibraryMusic
import androidx.compose.material.icons.filled.Pause
import androidx.compose.material.icons.filled.PlayArrow
import androidx.compose.material.icons.filled.Search
import androidx.compose.material.icons.filled.SettingsRemote
import androidx.compose.material.icons.filled.SkipNext
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.NavigationBarItemDefaults
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import com.miffle.posluchac.ui.MainViewModel
import com.miffle.posluchac.ui.screens.LibraryScreen
import com.miffle.posluchac.ui.screens.LocalNowPlayingSheet
import com.miffle.posluchac.ui.screens.PcSyncScreen
import com.miffle.posluchac.ui.screens.RemoteScreen
import com.miffle.posluchac.ui.screens.SearchDownloadsScreen
import com.miffle.posluchac.ui.theme.AccentAmber
import com.miffle.posluchac.ui.theme.BgPrimary
import com.miffle.posluchac.ui.theme.BgSecondary
import com.miffle.posluchac.ui.theme.PosluchacTheme
import com.miffle.posluchac.ui.theme.SurfaceCard
import com.miffle.posluchac.ui.theme.TextPrimary
import com.miffle.posluchac.ui.theme.TextSecondary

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
                viewModel.playExternalUri(uri)
            }
        }
    }
}

@Composable
private fun PosluchacApp(vm: MainViewModel) {
    // Default screen on launch is Медиатека (index 2)
    var selectedTab by rememberSaveable { mutableIntStateOf(2) }
    val localPlayerState by vm.localPlayerState.collectAsState()
    val showFullPlayer by vm.showFullPlayer.collectAsState()

    BackHandler(enabled = !showFullPlayer && selectedTab != 2) {
        selectedTab = 2
    }

    val tabs = listOf(
        "Пульт ПК" to Icons.Default.SettingsRemote,
        "Синк с ПК" to Icons.Default.CloudDownload,
        "Медиатека" to Icons.Default.LibraryMusic,
        "Поиск" to Icons.Default.Search
    )

    Scaffold(
        modifier = Modifier.statusBarsPadding(),
        containerColor = BgPrimary,
        bottomBar = {
            Column {
                localPlayerState.currentTrack?.let { track ->
                    Row(
                        modifier = Modifier
                            .fillMaxWidth()
                            .background(SurfaceCard)
                            .clickable { vm.openFullPlayer() }
                            .padding(horizontal = 14.dp, vertical = 8.dp),
                        verticalAlignment = Alignment.CenterVertically
                    ) {
                        Column(modifier = Modifier.weight(1f)) {
                            Text(track.title, color = TextPrimary, fontWeight = FontWeight.SemiBold, fontSize = 14.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                            Text(track.artist.ifBlank { "Офлайн-плеер" }, color = TextSecondary, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                        }
                        Spacer(Modifier.width(8.dp))
                        IconButton(onClick = { vm.localPlayer.togglePlayPause() }) {
                            Icon(
                                imageVector = if (localPlayerState.isPlaying) Icons.Default.Pause else Icons.Default.PlayArrow,
                                contentDescription = "Play/Pause",
                                tint = AccentAmber
                            )
                        }
                        IconButton(onClick = { vm.localPlayer.next() }) {
                            Icon(Icons.Default.SkipNext, contentDescription = "Next", tint = TextPrimary)
                        }
                    }
                }

                NavigationBar(containerColor = BgSecondary) {
                    tabs.forEachIndexed { idx, (label, icon) ->
                        NavigationBarItem(
                            selected = selectedTab == idx,
                            onClick = { selectedTab = idx },
                            icon = { Icon(icon, contentDescription = label) },
                            label = { Text(label, fontSize = 11.sp) },
                            colors = NavigationBarItemDefaults.colors(
                                selectedIconColor = AccentAmber,
                                selectedTextColor = AccentAmber,
                                unselectedIconColor = TextSecondary,
                                unselectedTextColor = TextSecondary,
                                indicatorColor = SurfaceCard
                            )
                        )
                    }
                }
            }
        }
    ) { innerPadding ->
        Column(modifier = Modifier.fillMaxSize().padding(innerPadding)) {
            when (selectedTab) {
                0 -> RemoteScreen(vm)
                1 -> PcSyncScreen(vm)
                2 -> LibraryScreen(vm)
                3 -> SearchDownloadsScreen(vm)
            }
        }
    }

    if (showFullPlayer && localPlayerState.currentTrack != null) {
        Box(modifier = Modifier.fillMaxSize()) {
            LocalNowPlayingSheet(vm)
        }
    }
}
