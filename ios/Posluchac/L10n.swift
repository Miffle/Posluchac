import Foundation

enum AppLanguage: String, CaseIterable {
    case ru
    case en

    static func fromCode(_ code: String?) -> AppLanguage {
        code == "en" ? .en : .ru
    }
}

struct AppStrings {
    // Tabs
    let tabLibrary: String
    let tabSearch: String
    let tabDownloads: String
    let tabRemote: String
    let tabSettings: String

    // Common
    let unknownArtist: String
    let cancel: String
    let close: String
    let save: String
    let delete: String
    let done: String
    let download: String
    let add: String
    let reset: String
    let play: String
    let playAll: String
    let tracksCount: (Int) -> String

    // Updates & Alerts
    let updateAvailableTitle: (String) -> String
    let downloadIpa: String
    let laterBtn: String
    let updateFallbackNotes: String
    let downloadingVersion: (String) -> String
    let appUpdateDownloadTitle: (String) -> String
    let savedToFiles: (String) -> String
    let downloadError: (String) -> String
    let latestVersionMsg: (String) -> String
    let checkUpdateError: (String) -> String
    let coreError: (String) -> String
    let shareLinkError: (String) -> String

    // Library
    let libraryTitle: String
    let defaultFolderName: String
    let indexingLibrary: String
    let searchLibraryPlaceholder: String
    let filterAll: String
    let filterArtists: String
    let filterFavourites: String
    let filterPlaylists: String
    let noFavouritesTitle: String
    let noFavouritesSubtitle: String
    let emptyLibraryTitle: String
    let emptyLibrarySubtitle: String
    let noArtistsTitle: String
    let noArtistsSubtitle: String
    let noAlbum: String
    let createPlaylist: String
    let noPlaylistsTitle: String
    let noPlaylistsSubtitle: String
    let newPlaylistTitle: String
    let playlistNamePlaceholder: String
    let createBtn: String
    let swipeQueue: String
    let swipeRemoveFav: String
    let swipeFav: String
    let addToQueueMenu: String
    let removeFromFavMenu: String
    let addToFavMenu: String
    let addToPlaylistMenu: String
    let editTagsMenu: String
    let deleteTrackTitle: (String) -> String
    let removeFromListOnly: String
    let deleteFileFromDevice: String
    let addedToQueue: String
    let alreadyInQueue: String
    let addedToPlaylist: (String) -> String
    let metadataSection: String
    let trackTitlePlaceholder: String
    let trackArtistPlaceholder: String
    let trackAlbumPlaceholder: String
    let editTrackTitle: String
    let createNewSection: String
    let playlistsSection: String
    let addToPlaylistTitle: String

    // Search & Downloads
    let searchTitle: String
    let sourcesBtnCount: (Int) -> String
    let searchPlaceholder: String
    let findBtn: String
    let filterAllFormats: String
    let coreNotLoadedTitle: String
    let coreNotLoadedSubtitle: String
    let searchingProgress: String
    let searchEmptyTitle: String
    let searchEmptySubtitle: String
    let fetchingMetadata: String
    let sourceAdded: String
    let sourcesUpdated: String
    let addJsonSourceSection: String
    let activeSourcesSection: String
    let noSourcesText: String
    let sourceItemsLine: (Int, String) -> String
    let sourcesSheetTitle: String
    let refreshBtn: String
    let torrentFilesSection: String
    let selectFilesTitle: String
    let noWifiTitle: String
    let noWifiDownloadCellular: String
    let noWifiMessage: String
    let downloadsTitle: String
    let noActiveDownloads: String
    let downloadsEmptyHint: String
    let downloadCompleted: (String) -> String
    let resumeBtn: String
    let pauseBtn: String

    // Remote
    let remoteTitle: String
    let connectedLabel: String
    let lanConnectionTitle: String
    let findPcBtn: String
    let ipPlaceholder: String
    let portPlaceholder: String
    let pinPlaceholder: String
    let enterPcIpError: String
    let invalidPcHostError: String
    let disconnectBtn: String
    let connectBtn: String
    let nothingPlaying: String

    // Full Player & Queue
    let nowPlaying: String
    let notSelected: String
    let queueEmpty: String
    let queueTitleCount: (Int) -> String

    // Settings
    let settingsTitle: String
    let settingsSubtitle: String
    let languageSectionTitle: String
    let languageSectionDesc: String
    let languageRu: String
    let languageEn: String
    let folderSectionTitle: String
    let folderSectionDesc: String
    let currentFolderLabel: (String) -> String
    let chooseFolderBtn: String
    let resetFolderBtn: String
    let rescanLibraryBtn: String
    let sourcesSectionTitle: String
    let sourcesSectionDesc: String
    let sourceUrlPlaceholder: String
    let syncAllBtn: String
    let cacheSectionTitle: String
    let cacheSectionDesc: String
    let cacheCurrentLabel: (String) -> String
    let cacheUnlimited: String
    let cacheClearBtn: String
    let cacheCleared: String
    let updatesSectionTitle: String
    let versionLabel: String
    let developerLabel: String
    let betaUpdatesToggle: String
    let checkUpdatesBtn: String
    let checkingUpdatesBtn: String
    let githubRepoBtn: String

    static let ru = AppStrings(
        tabLibrary: "Медиатека",
        tabSearch: "Поиск",
        tabDownloads: "Загрузки",
        tabRemote: "ПК",
        tabSettings: "Настройки",

        unknownArtist: "Неизвестный исполнитель",
        cancel: "Отмена",
        close: "Закрыть",
        save: "Сохранить",
        delete: "Удалить",
        done: "Готово",
        download: "Скачать",
        add: "Добавить",
        reset: "Сбросить",
        play: "Играть",
        playAll: "Играть всё",
        tracksCount: { "\($0) треков" },

        updateAvailableTitle: { "Доступно обновление \($0)" },
        downloadIpa: "Скачать .ipa",
        laterBtn: "Позже",
        updateFallbackNotes: "Доступна новая версия Posluchac для iOS.",
        downloadingVersion: { "Скачивание Posluchac v\($0)..." },
        appUpdateDownloadTitle: { "Обновление Posluchac v\($0)" },
        savedToFiles: { "Сохранено в Файлы: Posluchac-v\($0).ipa" },
        downloadError: { "Ошибка загрузки: \($0)" },
        latestVersionMsg: { "У вас последняя версия (v\($0))" },
        checkUpdateError: { "Ошибка проверки: \($0)" },
        coreError: { "Ошибка ядра: \($0)" },
        shareLinkError: { "Ошибка ссылки: \($0)" },

        libraryTitle: "Медиатека",
        defaultFolderName: "Папка приложения",
        indexingLibrary: "Индексация медиатеки...",
        searchLibraryPlaceholder: "Поиск треков, исполнителей...",
        filterAll: "Все треки",
        filterArtists: "Исполнители",
        filterFavourites: "Избранное",
        filterPlaylists: "Плейлисты",
        noFavouritesTitle: "Нет избранных треков",
        noFavouritesSubtitle: "Свайпните трек влево, чтобы добавить в избранное",
        emptyLibraryTitle: "Медиатека пуста",
        emptyLibrarySubtitle: "Выберите папку с музыкой в Настройках или скачайте треки во вкладке Поиск",
        noArtistsTitle: "Нет исполнителей",
        noArtistsSubtitle: "Добавьте музыку в медиатеку",
        noAlbum: "Без альбома",
        createPlaylist: "Создать плейлист",
        noPlaylistsTitle: "Нет плейлистов",
        noPlaylistsSubtitle: "Создайте первый плейлист",
        newPlaylistTitle: "Новый плейлист",
        playlistNamePlaceholder: "Название плейлиста",
        createBtn: "Создать",
        swipeQueue: "В очередь",
        swipeRemoveFav: "Убрать",
        swipeFav: "Избранное",
        addToQueueMenu: "Добавить в очередь",
        removeFromFavMenu: "Убрать из избранного",
        addToFavMenu: "В избранное",
        addToPlaylistMenu: "Добавить в плейлист",
        editTagsMenu: "Редактировать теги",
        deleteTrackTitle: { "Удалить «\($0)»?" },
        removeFromListOnly: "Убрать только из списка",
        deleteFileFromDevice: "Удалить файл с устройства",
        addedToQueue: "Добавлено в очередь",
        alreadyInQueue: "Трек уже в очереди",
        addedToPlaylist: { "Добавлено в «\($0)»" },
        metadataSection: "Метаданные",
        trackTitlePlaceholder: "Название",
        trackArtistPlaceholder: "Исполнитель",
        trackAlbumPlaceholder: "Альбом",
        editTrackTitle: "Редактировать трек",
        createNewSection: "Создать новый",
        playlistsSection: "Плейлисты",
        addToPlaylistTitle: "В плейлист",

        searchTitle: "Поиск",
        sourcesBtnCount: { "Источники (\($0))" },
        searchPlaceholder: "Исполнитель, альбом или трек...",
        findBtn: "Найти",
        filterAllFormats: "Все",
        coreNotLoadedTitle: "Торрент-ядро не загружено",
        coreNotLoadedSubtitle: "Соберите PosluchacCore.xcframework для поиска и загрузки торрентов",
        searchingProgress: "Поиск...",
        searchEmptyTitle: "Поиск музыки по торрентам",
        searchEmptySubtitle: "Добавьте JSON-источники в Настройках и введите запрос",
        fetchingMetadata: "Получение метаданных торрента...",
        sourceAdded: "Источник добавлен",
        sourcesUpdated: "Источники обновлены",
        addJsonSourceSection: "Добавить JSON-источник",
        activeSourcesSection: "Активные источники",
        noSourcesText: "Нет источников",
        sourceItemsLine: { "\($0) раздач • \($1)" },
        sourcesSheetTitle: "Источники",
        refreshBtn: "Обновить",
        torrentFilesSection: "Файлы торрента",
        selectFilesTitle: "Выбор файлов",
        noWifiTitle: "Нет Wi-Fi подключения",
        noWifiDownloadCellular: "Скачать по сотовой сети",
        noWifiMessage: "Вы используете мобильный интернет. Скачивание торрента может расходовать много трафика.",
        downloadsTitle: "Загрузки",
        noActiveDownloads: "Нет активных загрузок",
        downloadsEmptyHint: "После завершения загрузки торрент автоматически закрывается, а треки переносятся в вашу папку",
        downloadCompleted: { "Загрузка завершена: \($0)" },
        resumeBtn: "Продолжить",
        pauseBtn: "Пауза",

        remoteTitle: "ПК",
        connectedLabel: "Подключено",
        lanConnectionTitle: "Подключение по LAN",
        findPcBtn: "Найти ПК",
        ipPlaceholder: "IP-адрес (напр. 192.168.1.10)",
        portPlaceholder: "Порт",
        pinPlaceholder: "PIN-код с ПК",
        enterPcIpError: "Введите IP-адрес ПК",
        invalidPcHostError: "Некорректный адрес ПК",
        disconnectBtn: "Отключиться",
        connectBtn: "Подключиться",
        nothingPlaying: "Ничего не играет",

        nowPlaying: "Сейчас играет",
        notSelected: "Не выбрано",
        queueEmpty: "Очередь пуста",
        queueTitleCount: { "Очередь (\($0))" },

        settingsTitle: "Настройки",
        settingsSubtitle: "Параметры плеера и приложения",
        languageSectionTitle: "Язык интерфейса",
        languageSectionDesc: "Выберите предпочитаемый язык приложения",
        languageRu: "Русский",
        languageEn: "English",
        folderSectionTitle: "Папка медиатеки и загрузок",
        folderSectionDesc: "Выбранная папка индексируется автоматически и используется для сохранения треков.",
        currentFolderLabel: { "Текущая: \($0)" },
        chooseFolderBtn: "Выбрать папку",
        resetFolderBtn: "Сбросить на папку приложения",
        rescanLibraryBtn: "Пересканировать",
        sourcesSectionTitle: "Источники поиска (JSON)",
        sourcesSectionDesc: "Каталоги раздач в формате JSON. По умолчанию подключён индекс RuTracker; можно добавлять свои ссылки.",
        sourceUrlPlaceholder: "URL источника (.json)",
        syncAllBtn: "Обновить все",
        cacheSectionTitle: "Кэш стриминга и торрентов",
        cacheSectionDesc: "Автоматическая очистка старых неактивных файлов кэша при превышении лимита",
        cacheCurrentLabel: { "Занято: \($0)" },
        cacheUnlimited: "Без ограничений",
        cacheClearBtn: "Очистить кэш",
        cacheCleared: "Кэш очищен",
        updatesSectionTitle: "Обновления и о приложении",
        versionLabel: "Версия",
        developerLabel: "Разработчик",
        betaUpdatesToggle: "Бета-обновления (Pre-release)",
        checkUpdatesBtn: "Проверить обновления",
        checkingUpdatesBtn: "Проверка...",
        githubRepoBtn: "GitHub Репозиторий"
    )

    static let en = AppStrings(
        tabLibrary: "Library",
        tabSearch: "Search",
        tabDownloads: "Downloads",
        tabRemote: "PC",
        tabSettings: "Settings",

        unknownArtist: "Unknown Artist",
        cancel: "Cancel",
        close: "Close",
        save: "Save",
        delete: "Delete",
        done: "Done",
        download: "Download",
        add: "Add",
        reset: "Reset",
        play: "Play",
        playAll: "Play all",
        tracksCount: { $0 == 1 ? "1 track" : "\($0) tracks" },

        updateAvailableTitle: { "Update available \($0)" },
        downloadIpa: "Download .ipa",
        laterBtn: "Later",
        updateFallbackNotes: "A new version of Posluchac for iOS is available.",
        downloadingVersion: { "Downloading Posluchac v\($0)..." },
        appUpdateDownloadTitle: { "Posluchac Update v\($0)" },
        savedToFiles: { "Saved to Files: Posluchac-v\($0).ipa" },
        downloadError: { "Download error: \($0)" },
        latestVersionMsg: { "You have the latest version (v\($0))" },
        checkUpdateError: { "Update check failed: \($0)" },
        coreError: { "Core error: \($0)" },
        shareLinkError: { "Link error: \($0)" },

        libraryTitle: "Library",
        defaultFolderName: "App folder",
        indexingLibrary: "Indexing library...",
        searchLibraryPlaceholder: "Search tracks, artists...",
        filterAll: "All tracks",
        filterArtists: "Artists",
        filterFavourites: "Favourites",
        filterPlaylists: "Playlists",
        noFavouritesTitle: "No favourite tracks",
        noFavouritesSubtitle: "Swipe a track left to add it to favourites",
        emptyLibraryTitle: "Library is empty",
        emptyLibrarySubtitle: "Choose a music folder in Settings or download tracks from the Search tab",
        noArtistsTitle: "No artists",
        noArtistsSubtitle: "Add music to your library",
        noAlbum: "No album",
        createPlaylist: "Create playlist",
        noPlaylistsTitle: "No playlists",
        noPlaylistsSubtitle: "Create your first playlist",
        newPlaylistTitle: "New playlist",
        playlistNamePlaceholder: "Playlist name",
        createBtn: "Create",
        swipeQueue: "Queue",
        swipeRemoveFav: "Remove",
        swipeFav: "Favourite",
        addToQueueMenu: "Add to queue",
        removeFromFavMenu: "Remove from favourites",
        addToFavMenu: "Add to favourites",
        addToPlaylistMenu: "Add to playlist",
        editTagsMenu: "Edit tags",
        deleteTrackTitle: { "Delete \"\($0)\"?" },
        removeFromListOnly: "Remove from list only",
        deleteFileFromDevice: "Delete file from device",
        addedToQueue: "Added to queue",
        alreadyInQueue: "Already in queue",
        addedToPlaylist: { "Added to \"\($0)\"" },
        metadataSection: "Metadata",
        trackTitlePlaceholder: "Title",
        trackArtistPlaceholder: "Artist",
        trackAlbumPlaceholder: "Album",
        editTrackTitle: "Edit track",
        createNewSection: "Create new",
        playlistsSection: "Playlists",
        addToPlaylistTitle: "Add to playlist",

        searchTitle: "Search",
        sourcesBtnCount: { "Sources (\($0))" },
        searchPlaceholder: "Artist, album, or track...",
        findBtn: "Search",
        filterAllFormats: "All",
        coreNotLoadedTitle: "Torrent core not loaded",
        coreNotLoadedSubtitle: "Build PosluchacCore.xcframework to search and download torrents",
        searchingProgress: "Searching...",
        searchEmptyTitle: "Search music on torrents",
        searchEmptySubtitle: "Add JSON sources in Settings and enter a query",
        fetchingMetadata: "Fetching torrent metadata...",
        sourceAdded: "Source added",
        sourcesUpdated: "Sources updated",
        addJsonSourceSection: "Add JSON source",
        activeSourcesSection: "Active sources",
        noSourcesText: "No sources",
        sourceItemsLine: { "\($0) releases • \($1)" },
        sourcesSheetTitle: "Sources",
        refreshBtn: "Refresh",
        torrentFilesSection: "Torrent files",
        selectFilesTitle: "Select files",
        noWifiTitle: "No Wi-Fi connection",
        noWifiDownloadCellular: "Download over cellular",
        noWifiMessage: "You are on cellular data. Downloading torrents can consume a lot of mobile data.",
        downloadsTitle: "Downloads",
        noActiveDownloads: "No active downloads",
        downloadsEmptyHint: "Once finished, the torrent closes automatically and tracks move to your folder",
        downloadCompleted: { "Download finished: \($0)" },
        resumeBtn: "Resume",
        pauseBtn: "Pause",

        remoteTitle: "PC",
        connectedLabel: "Connected",
        lanConnectionTitle: "LAN Connection",
        findPcBtn: "Find PC",
        ipPlaceholder: "IP address (e.g. 192.168.1.10)",
        portPlaceholder: "Port",
        pinPlaceholder: "PC PIN code",
        enterPcIpError: "Enter PC IP address",
        invalidPcHostError: "Invalid PC address",
        disconnectBtn: "Disconnect",
        connectBtn: "Connect",
        nothingPlaying: "Nothing playing",

        nowPlaying: "Now Playing",
        notSelected: "Not selected",
        queueEmpty: "Queue is empty",
        queueTitleCount: { "Queue (\($0))" },

        settingsTitle: "Settings",
        settingsSubtitle: "Player and app preferences",
        languageSectionTitle: "Interface language",
        languageSectionDesc: "Choose your preferred app language",
        languageRu: "Русский",
        languageEn: "English",
        folderSectionTitle: "Library & downloads folder",
        folderSectionDesc: "The selected folder is indexed automatically and used to store downloaded tracks.",
        currentFolderLabel: { "Current: \($0)" },
        chooseFolderBtn: "Choose folder",
        resetFolderBtn: "Reset to app folder",
        rescanLibraryBtn: "Rescan",
        sourcesSectionTitle: "Search Sources (JSON)",
        sourcesSectionDesc: "JSON release catalogs. The default RuTracker index is preconfigured; you can add custom URLs.",
        sourceUrlPlaceholder: "Source URL (.json)",
        syncAllBtn: "Sync all",
        cacheSectionTitle: "Streaming & Torrent Cache",
        cacheSectionDesc: "Automatically deletes oldest inactive cached files when exceeding the limit",
        cacheCurrentLabel: { "Used: \($0)" },
        cacheUnlimited: "Unlimited",
        cacheClearBtn: "Clear cache",
        cacheCleared: "Cache cleared",
        updatesSectionTitle: "Updates & About",
        versionLabel: "Version",
        developerLabel: "Developer",
        betaUpdatesToggle: "Beta updates (Pre-release)",
        checkUpdatesBtn: "Check for updates",
        checkingUpdatesBtn: "Checking...",
        githubRepoBtn: "GitHub Repository"
    )
}
