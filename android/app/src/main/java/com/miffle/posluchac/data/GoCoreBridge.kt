package com.miffle.posluchac.data

import kotlinx.serialization.json.Json
import org.json.JSONObject

/**
 * Reflection bridge to the Go mobile AAR (`mobile.Mobile`) built by `gomobile bind`.
 * Allows the Android app to compile and run LAN features even when NDK/posluchac.aar
 * is not present locally, while enabling full torrent/sources support in CI and NDK builds.
 */
object GoCoreBridge {
    private val json = Json { ignoreUnknownKeys = true; coerceInputValues = true }

    private val mobileClass: Class<*>? by lazy {
        try {
            Class.forName("mobile.Mobile")
        } catch (_: Throwable) {
            null
        }
    }

    val isAvailable: Boolean
        get() = mobileClass != null

    fun init(dataDir: String, downloadDir: String): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("init", String::class.java, String::class.java)
            .invoke(null, dataDir, downloadDir) as? String ?: ""
    }

    fun search(query: String, formatFilter: String): List<SearchResult> {
        val cls = mobileClass ?: return emptyList()
        val raw = cls.getMethod("search", String::class.java, String::class.java)
            .invoke(null, query, formatFilter) as? String ?: "[]"
        return runCatching { json.decodeFromString<List<SearchResult>>(raw) }.getOrDefault(emptyList())
    }

    fun listSources(): List<SourceItem> {
        val cls = mobileClass ?: return emptyList()
        val raw = cls.getMethod("listSources").invoke(null) as? String ?: "[]"
        return runCatching { json.decodeFromString<List<SourceItem>>(raw) }.getOrDefault(emptyList())
    }

    fun addSource(url: String): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("addSource", String::class.java).invoke(null, url) as? String ?: ""
    }

    fun syncSources(): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("syncSources").invoke(null) as? String ?: ""
    }

    fun addFromResultPending(magnetUri: String, title: String): PendingTorrent {
        val cls = mobileClass ?: return PendingTorrent(error = "Go core AAR not bundled")
        val raw = cls.getMethod("addFromResultPending", String::class.java, String::class.java)
            .invoke(null, magnetUri, title) as? String ?: "{}"
        return runCatching { json.decodeFromString<PendingTorrent>(raw) }
            .getOrDefault(PendingTorrent(error = "Invalid response"))
    }

    fun downloadSelectedFiles(infoHash: String, selectedPaths: List<String>): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        val pathsJson = json.encodeToString(kotlinx.serialization.builtins.ListSerializer(kotlinx.serialization.serializer<String>()), selectedPaths)
        return cls.getMethod("downloadSelectedFiles", String::class.java, String::class.java)
            .invoke(null, infoHash, pathsJson) as? String ?: ""
    }

    fun getProgress(): List<DownloadProgress> {
        val cls = mobileClass ?: return emptyList()
        val raw = cls.getMethod("getProgress").invoke(null) as? String ?: "[]"
        return runCatching { json.decodeFromString<List<DownloadProgress>>(raw) }.getOrDefault(emptyList())
    }

    fun pauseTorrent(infoHash: String): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("pauseTorrent", String::class.java).invoke(null, infoHash) as? String ?: ""
    }

    fun resumeTorrent(infoHash: String): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("resumeTorrent", String::class.java).invoke(null, infoHash) as? String ?: ""
    }

    fun removeTorrent(infoHash: String, deleteFiles: Boolean): String {
        val cls = mobileClass ?: return "Go core AAR not bundled"
        return cls.getMethod("removeTorrent", String::class.java, Boolean::class.javaPrimitiveType)
            .invoke(null, infoHash, deleteFiles) as? String ?: ""
    }

    fun cancelPendingTorrent(infoHash: String) {
        val cls = mobileClass ?: return
        runCatching {
            cls.getMethod("cancelPendingTorrent", String::class.java).invoke(null, infoHash)
        }
    }

    fun downloadSharedTrack(rawUrl: String): JSONObject {
        val cls = mobileClass ?: return JSONObject().put("error", "Go core AAR not bundled")
        val raw = cls.getMethod("downloadSharedTrack", String::class.java).invoke(null, rawUrl) as? String ?: "{}"
        return runCatching { JSONObject(raw) }.getOrDefault(JSONObject())
    }
}
