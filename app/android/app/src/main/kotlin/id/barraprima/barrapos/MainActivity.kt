package id.barraprima.barrapos

import android.content.Intent
import android.media.AudioManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import io.flutter.plugin.common.EventChannel
import io.flutter.plugin.common.MethodChannel
import java.util.concurrent.Executors

class MainActivity : FlutterActivity() {
    private val io = Executors.newSingleThreadExecutor()

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        val messenger = flutterEngine.dartExecutor.binaryMessenger
        val store = Store(this)
        val printer = Printer(this)

        EventChannel(messenger, "barrapos/events").setStreamHandler(object : EventChannel.StreamHandler {
            override fun onListen(arguments: Any?, events: EventChannel.EventSink) {
                Bridge.sink = { events.success(it) }
                events.success(mapOf("type" to "state", "state" to Bridge.state))
            }
            override fun onCancel(arguments: Any?) { Bridge.sink = null }
        })

        MethodChannel(messenger, "barrapos/native").setMethodCallHandler { call, result ->
            when (call.method) {
                "status" -> result.success(mapOf("paired" to store.paired, "device_id" to store.deviceId,
                    "api_base" to store.apiBase, "state" to Bridge.state, "voice" to store.voice,
                    "speechStyle" to store.speechStyle, "voices" to Bridge.voices, "chime" to store.chime, "speak" to store.speakEnabled))
                "setCredentials" -> {
                    store.setCredentials(call.argument<String>("api_base")!!, call.argument<String>("device_id")!!,
                        call.argument<String>("refresh_token")!!)
                    SoundboxService.start(this, SoundboxService.ACTION_RECONNECT)
                    result.success(null)
                }
                "accessToken" -> io.execute {
                    try {
                        val t = store.accessToken()
                        runOnUiThread { result.success(t) }
                    } catch (e: Store.Revoked) {
                        runOnUiThread { result.error("revoked", "device revoked", null) }
                    } catch (e: Exception) {
                        runOnUiThread { result.error("offline", e.message, null) }
                    }
                }
                "startService" -> { SoundboxService.start(this); result.success(null) }
                "unpair" -> {
                    SoundboxService.stop(this)
                    store.clear()
                    result.success(null)
                }
                "setSpeechStyle" -> {
                    val style = call.argument<String>("style")
                    if (style == null || style !in Announcer.styles) {
                        result.error("invalid_style", "Unknown speech style", null)
                    } else {
                        store.speechStyle = style
                        result.success(null)
                    }
                }
                "setVoice" -> {
                    val voice = call.argument<String>("voice")
                    if (voice == null || (voice.isNotEmpty() && voice !in Bridge.voices)) {
                        result.error("invalid_voice", "Unknown voice", null)
                    } else {
                        store.voice = voice
                        result.success(null)
                    }
                }
                "previewVoice" -> {
                    SoundboxService.start(this, SoundboxService.ACTION_VOICE)
                    result.success(null)
                }
                "setChime" -> {
                    val chime = call.argument<String>("chime")
                    if (chime == null || chime !in Announcer.tones) {
                        result.error("invalid_chime", "Unknown payment tone", null)
                    } else {
                        store.chime = chime
                        result.success(null)
                    }
                }
                "previewChime" -> {
                    SoundboxService.start(this, SoundboxService.ACTION_PREVIEW, chime = call.argument<String>("chime"))
                    result.success(null)
                }
                "setSpeak" -> { store.speakEnabled = call.argument<Boolean>("on") ?: true; result.success(null) }
                "testSound" -> {
                    SoundboxService.start(this, SoundboxService.ACTION_TEST, (call.argument<Number>("amount") ?: 25000).toLong())
                    result.success(null)
                }
                "health" -> result.success(Health.report(this, null) + mapOf("state" to Bridge.state))
                "openBatterySettings" -> {
                    startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, Uri.parse("package:$packageName")))
                    result.success(null)
                }
                "openNotificationSettings" -> {
                    startActivity(Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, packageName))
                    result.success(null)
                }
                "openAppSettings" -> {
                    startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.parse("package:$packageName")))
                    result.success(null)
                }
                "openTtsSettings" -> {
                    startActivity(Intent("com.android.settings.TTS_SETTINGS"))
                    result.success(null)
                }
                "raiseVolume" -> {
                    val audio = getSystemService(AUDIO_SERVICE) as AudioManager
                    val max = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
                    audio.setStreamVolume(AudioManager.STREAM_MUSIC, max * 8 / 10, AudioManager.FLAG_SHOW_UI)
                    result.success(null)
                }
                // Back on the home screen keeps the app alive in the background
                // instead of closing it.
                "background" -> { moveTaskToBack(true); result.success(null) }
                "openUrl" -> {
                    startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(call.argument<String>("url"))))
                    result.success(null)
                }
                "printerStatus" -> result.success(mapOf("address" to printer.address, "name" to printer.name,
                    "width" to printer.width, "permission" to printer.hasPermission()))
                "printerWidth" -> result.success(printer.width)
                "setPrinter" -> {
                    printer.save(call.argument<String>("address") ?: "", call.argument<String>("name") ?: "",
                        call.argument<Int>("width") ?: 32)
                    result.success(null)
                }
                "bondedPrinters" -> {
                    if (!printer.hasPermission()) {
                        requestPermissions(arrayOf(android.Manifest.permission.BLUETOOTH_CONNECT), 7)
                        result.error("permission", "bluetooth permission", null)
                    } else io.execute {
                        try {
                            val list = printer.bonded()
                            runOnUiThread { result.success(list) }
                        } catch (e: Exception) {
                            runOnUiThread { result.error("bluetooth", e.message, null) }
                        }
                    }
                }
                "printLines" -> io.execute {
                    try {
                        printer.print(call.argument<List<String>>("lines") ?: emptyList())
                        runOnUiThread { result.success(null) }
                    } catch (e: Exception) {
                        runOnUiThread { result.error("print", e.message, null) }
                    }
                }
                "sdk" -> result.success(Build.VERSION.SDK_INT)
                else -> result.notImplemented()
            }
        }
    }
}
