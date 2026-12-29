package id.barraprima.barrapos

import android.os.Handler
import android.os.Looper

/**
 * Hands service events to Flutter when the app is open. The service keeps
 * working without it; Flutter catches up through the API when it starts.
 */
object Bridge {
    private val main = Handler(Looper.getMainLooper())
    @Volatile var sink: ((Map<String, Any?>) -> Unit)? = null
    @Volatile var voices: List<String> = emptyList()
    @Volatile var connected: Boolean = false
    @Volatile var lastMessageAt: Long = 0
    @Volatile var state: String = "stopped"
        private set // stopped, connecting, connected, offline, revoked

    fun emit(event: Map<String, Any?>) {
        val s = sink ?: return
        main.post { s(event) }
    }

    fun update(value: String) {
        state = value
        connected = value == "connected"
        emit(mapOf("type" to "state", "state" to value))
    }
}
