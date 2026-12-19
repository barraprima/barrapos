package id.barraprima.barrapos

import android.app.NotificationManager
import android.bluetooth.BluetoothAdapter
import android.bluetooth.BluetoothProfile
import android.content.Context
import android.media.AudioDeviceInfo
import android.media.AudioManager
import android.os.Build
import android.os.PowerManager
import androidx.core.app.NotificationManagerCompat

/** What can stop the phone from announcing a payment (PRD: device check). */
object Health {
    fun report(context: Context, announcer: Announcer?): Map<String, Any?> {
        val audio = context.getSystemService(Context.AUDIO_SERVICE) as AudioManager
        val power = context.getSystemService(Context.POWER_SERVICE) as PowerManager
        val notif = context.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager
        val max = audio.getStreamMaxVolume(AudioManager.STREAM_MUSIC)
        val vol = audio.getStreamVolume(AudioManager.STREAM_MUSIC)
        val outputs = audio.getDevices(AudioManager.GET_DEVICES_OUTPUTS).map { it.type }
        val bluetooth = outputs.any {
            it == AudioDeviceInfo.TYPE_BLUETOOTH_A2DP || it == AudioDeviceInfo.TYPE_BLUETOOTH_SCO
        }
        return mapOf(
            "connected" to Bridge.connected,
            "last_message_ms_ago" to if (Bridge.lastMessageAt == 0L) null else System.currentTimeMillis() - Bridge.lastMessageAt,
            "volume_pct" to if (max > 0) vol * 100 / max else 0,
            "ringer_mode" to audio.ringerMode,
            "dnd" to (notif.currentInterruptionFilter > NotificationManager.INTERRUPTION_FILTER_ALL),
            "battery_opt_ignored" to power.isIgnoringBatteryOptimizations(context.packageName),
            "notifications_enabled" to NotificationManagerCompat.from(context).areNotificationsEnabled(),
            "bluetooth_audio" to bluetooth,
            "tts_indonesian" to (announcer?.hasIndonesianVoice ?: false),
            "manufacturer" to Build.MANUFACTURER,
            "model" to Build.MODEL,
            "android" to Build.VERSION.RELEASE,
            "sdk" to Build.VERSION.SDK_INT,
            "app_version" to BuildConfig.VERSION_NAME,
        )
    }
}
