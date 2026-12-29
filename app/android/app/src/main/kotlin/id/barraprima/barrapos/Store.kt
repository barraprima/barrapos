package id.barraprima.barrapos

import android.content.Context
import android.content.SharedPreferences
import okhttp3.MediaType.Companion.toMediaType
import okhttp3.OkHttpClient
import okhttp3.Request
import okhttp3.RequestBody.Companion.toRequestBody
import org.json.JSONObject
import java.time.Instant
import java.util.concurrent.TimeUnit

/**
 * Device credentials and the list of payments already announced.
 *
 * The native side owns the tokens: the service needs them while Flutter is
 * not running, and one owner avoids two parallel refreshes. Flutter asks
 * for an access token through the method channel.
 */
class Store(context: Context) {
    private val prefs: SharedPreferences =
        context.applicationContext.getSharedPreferences("barrapos", Context.MODE_PRIVATE)

    class Revoked : Exception("device revoked")

    val apiBase: String get() = prefs.getString("api_base", "") ?: ""
    val paired: Boolean get() = prefs.getString("refresh_token", null) != null && apiBase.isNotEmpty()
    val deviceId: String get() = prefs.getString("device_id", "") ?: ""

    fun setCredentials(apiBase: String, deviceId: String, refreshToken: String) {
        prefs.edit()
            .putString("api_base", apiBase.trimEnd('/'))
            .putString("device_id", deviceId)
            .putString("refresh_token", refreshToken)
            .remove("access_token").remove("access_expiry")
            .apply()
    }

    fun clear() {
        prefs.edit().clear().apply()
    }

    /** Returns a valid access token, refreshing it when it expires within a minute. */
    @Synchronized
    fun accessToken(): String {
        val token = prefs.getString("access_token", null)
        val expiry = prefs.getLong("access_expiry", 0)
        if (token != null && expiry - 60_000 > System.currentTimeMillis()) return token
        val refresh = prefs.getString("refresh_token", null) ?: throw Revoked()
        val body = JSONObject().put("refresh_token", refresh).toString()
            .toRequestBody("application/json".toMediaType())
        val req = Request.Builder().url("$apiBase/v1/app/token").post(body).build()
        http.newCall(req).execute().use { resp ->
            if (resp.code == 401) throw Revoked()
            if (!resp.isSuccessful) throw java.io.IOException("token refresh: HTTP ${resp.code}")
            val json = JSONObject(resp.body!!.string())
            val access = json.getString("access_token")
            val exp = Instant.parse(json.getString("expires_at")).toEpochMilli()
            prefs.edit().putString("access_token", access).putLong("access_expiry", exp).apply()
            return access
        }
    }

    /** True the first time a payment is seen; false for a repeat. */
    @Synchronized
    fun firstTime(paymentId: String): Boolean {
        val seen = (prefs.getString("played", "") ?: "").split(',').filter { it.isNotEmpty() }
        if (paymentId in seen) return false
        val next = (seen + paymentId).takeLast(300)
        prefs.edit().putString("played", next.joinToString(",")).apply()
        return true
    }

    // Older builds stored either a style or an Android voice name in "voice".
    private val legacyChoice get() = prefs.getString("voice", null)
    var voice: String
        get() = prefs.getString("voice_id", null)
            ?: legacyChoice?.takeUnless { it in Announcer.styles }.orEmpty()
        set(value) { prefs.edit().putString("voice_id", value).apply() }

    var speechStyle: String
        get() = prefs.getString("speech_style", null)
            ?: legacyChoice?.takeIf { it in Announcer.styles } ?: "normal"
        set(value) { prefs.edit().putString("speech_style", value).apply() }

    var chime: String
        get() = prefs.getString("chime", "classic") ?: "classic"
        set(value) { prefs.edit().putString("chime", value).apply() }

    var speakEnabled: Boolean
        get() = prefs.getBoolean("speak", true)
        set(v) { prefs.edit().putBoolean("speak", v).apply() }

    companion object {
        val http: OkHttpClient = OkHttpClient.Builder()
            .connectTimeout(10, TimeUnit.SECONDS)
            .readTimeout(15, TimeUnit.SECONDS)
            .build()
    }
}
