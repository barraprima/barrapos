package id.barraprima.barrapos

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.Handler
import android.os.HandlerThread
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.app.ServiceCompat
import okhttp3.Request
import okhttp3.Response
import okhttp3.WebSocket
import okhttp3.WebSocketListener
import org.json.JSONObject
import java.text.NumberFormat
import java.util.Locale
import java.util.concurrent.TimeUnit

/**
 * Foreground service: keeps one WebSocket to the push gateway, announces
 * each payment, ACKs it, and reconnects with backoff. The server resends
 * unACKed deliveries and replays the last 24 h on connect, so a dropped
 * connection loses nothing; payment ids already played are skipped.
 */
class SoundboxService : Service() {
    private lateinit var store: Store
    private lateinit var announcer: Announcer
    private lateinit var worker: Handler
    private lateinit var thread: HandlerThread
    private var socket: WebSocket? = null
    private var attempt = 0
    private var running = false
    private val client = Store.http.newBuilder()
        .readTimeout(0, TimeUnit.MILLISECONDS)
        .pingInterval(30, TimeUnit.SECONDS)
        .build()

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        store = Store(this)
        announcer = Announcer(this, store)
        thread = HandlerThread("soundbox").also { it.start() }
        worker = Handler(thread.looper)
        createChannels()
    }

    private var preview: Runnable? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (!running) startInForeground("Menghubungkan…")
        if (!store.paired) {
            stopSelf()
            return START_NOT_STICKY
        }
        when (intent?.action) {
            ACTION_VOICE -> worker.post { announcer.previewVoice() }
            ACTION_PREVIEW -> {
                val id = intent.getStringExtra("chime") ?: store.chime
                // Rapid taps should not queue previews ahead of a payment.
                preview?.let { worker.removeCallbacks(it) }
                preview = Runnable { announcer.chime(id) }.also { worker.post(it) }
            }
            ACTION_TEST -> {
                val amount = intent.getLongExtra("amount", 25000)
                worker.post { announcer.announcePayment(amount, store.speakEnabled, store.chime) }
            }
        }
        if (!running) {
            running = true
            worker.post { connect() }
            worker.postDelayed(healthTick, HEALTH_EVERY_MS)
        } else if (intent?.action == ACTION_RECONNECT) {
            // New credentials (a login can move this phone to another
            // outlet): drop the socket; onClosed/onFailure reconnects.
            worker.post {
                val old = socket
                socket = null
                old?.cancel()
                attempt = 0
                connect()
            }
        }
        return START_STICKY
    }

    override fun onDestroy() {
        running = false
        socket?.close(1000, "service stopped")
        worker.removeCallbacksAndMessages(null)
        thread.quitSafely()
        announcer.shutdown()
        Bridge.update("stopped")
        super.onDestroy()
    }

    private fun connect() {
        if (!running) return
        Bridge.update("connecting")
        val token = try {
            store.accessToken()
        } catch (e: Store.Revoked) {
            Log.w(TAG, "device revoked; stopping")
            Bridge.update("revoked")
            notifyState("Perangkat dicabut. Pasangkan ulang di aplikasi.")
            stopSelf()
            return
        } catch (e: Exception) {
            Log.w(TAG, "token refresh failed: ${e.message}")
            scheduleReconnect()
            return
        }
        val url = store.apiBase.replaceFirst("http", "ws") + "/v1/ws"
        val req = Request.Builder().url(url).header("Authorization", "Bearer $token").build()
        socket = client.newWebSocket(req, listener)
    }

    private fun scheduleReconnect() {
        if (!running) return
        Bridge.update("offline")
        notifyState("Terputus · menyambung ulang")
        val delay = minOf(30_000L, 1_000L shl minOf(attempt, 5)) // 1 s .. 30 s
        attempt++
        worker.postDelayed({ connect() }, delay)
    }

    private val listener = object : WebSocketListener() {
        override fun onOpen(webSocket: WebSocket, response: Response) {
            attempt = 0
            Bridge.lastMessageAt = System.currentTimeMillis()
            Bridge.update("connected")
            notifyState("Aktif · siap mengumumkan pembayaran")
            sendHealth(webSocket)
        }

        override fun onMessage(webSocket: WebSocket, text: String) {
            Bridge.lastMessageAt = System.currentTimeMillis()
            val msg = try { JSONObject(text) } catch (e: Exception) { return }
            if (msg.optString("type") == "delivery") {
                handleDelivery(webSocket, msg.getJSONObject("delivery"))
            }
        }

        override fun onClosing(webSocket: WebSocket, code: Int, reason: String) {
            webSocket.close(1000, null)
        }

        override fun onClosed(webSocket: WebSocket, code: Int, reason: String) {
            if (webSocket === socket) worker.post { scheduleReconnect() }
        }

        override fun onFailure(webSocket: WebSocket, t: Throwable, response: Response?) {
            Log.w(TAG, "socket failure: ${t.message} (HTTP ${response?.code})")
            if (response?.code == 401) {
                // Access token rejected: drop it so connect() refreshes.
                getSharedPreferences("barrapos", Context.MODE_PRIVATE).edit()
                    .remove("access_token").apply()
            }
            if (webSocket === socket) worker.post { scheduleReconnect() }
        }
    }

    private fun handleDelivery(ws: WebSocket, d: JSONObject) {
        val paymentId = d.optString("payment_id")
        val amount = d.optLong("amount")
        if (store.firstTime(paymentId)) {
            val wake = (getSystemService(Context.POWER_SERVICE) as PowerManager)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "barrapos:announce")
            wake.acquire(10_000)
            announcer.announcePayment(amount, d.optBoolean("speak", true) && store.speakEnabled, store.chime)
            showPayment(amount, d.optString("issuer"))
        }
        // ACK after announcing (or for a repeat already announced).
        ws.send(JSONObject().put("type", "ack").put("delivery_id", d.optString("delivery_id")).toString())
        Bridge.emit(mapOf(
            "type" to "payment",
            "payment_id" to paymentId,
            "amount" to amount,
            "method" to d.optString("method"),
            "issuer" to d.optString("issuer"),
            "paid_at" to d.optString("paid_at"),
            "intent_id" to d.optString("intent_id"),
            "request_id" to d.optString("request_id"),
        ))
    }

    private val healthTick = object : Runnable {
        override fun run() {
            socket?.let { sendHealth(it) }
            worker.postDelayed(this, HEALTH_EVERY_MS)
        }
    }

    private fun sendHealth(ws: WebSocket) {
        val report = JSONObject(Health.report(this, announcer))
        ws.send(JSONObject().put("type", "health").put("report", report).toString())
    }

    private fun createChannels() {
        val nm = getSystemService(NotificationManager::class.java)
        nm.createNotificationChannel(NotificationChannel(CH_SERVICE, "Status soundbox", NotificationManager.IMPORTANCE_LOW))
        nm.createNotificationChannel(NotificationChannel(CH_PAYMENT, "Pembayaran masuk", NotificationManager.IMPORTANCE_HIGH)
            .apply { setSound(null, null) }) // the announcer plays the sound
    }

    private fun openApp(): PendingIntent = PendingIntent.getActivity(
        this, 0, Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),
        PendingIntent.FLAG_IMMUTABLE,
    )

    private fun stateNotification(text: String): Notification =
        NotificationCompat.Builder(this, CH_SERVICE)
            .setSmallIcon(android.R.drawable.stat_sys_speakerphone)
            .setContentTitle("BarraPOS")
            .setContentText(text)
            .setOngoing(true)
            .setContentIntent(openApp())
            .build()

    private fun startInForeground(text: String) {
        val type = if (Build.VERSION.SDK_INT >= 34) ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE else 0
        ServiceCompat.startForeground(this, NOTIF_SERVICE, stateNotification(text), type)
    }

    private fun notifyState(text: String) {
        getSystemService(NotificationManager::class.java).notify(NOTIF_SERVICE, stateNotification(text))
    }

    private fun showPayment(amount: Long, issuer: String) {
        val rp = "Rp " + NumberFormat.getIntegerInstance(Locale.forLanguageTag("id-ID")).format(amount)
        val n = NotificationCompat.Builder(this, CH_PAYMENT)
            .setSmallIcon(android.R.drawable.stat_sys_speakerphone)
            .setContentTitle("Pembayaran diterima $rp")
            .setContentText(if (issuer.isNotEmpty()) "QRIS · $issuer" else "QRIS")
            .setAutoCancel(true)
            .setContentIntent(openApp())
            .build()
        getSystemService(NotificationManager::class.java).notify((System.currentTimeMillis() % 100000).toInt() + 10, n)
    }

    companion object {
        const val TAG = "BarraSoundbox"
        const val ACTION_VOICE = "id.barraprima.barrapos.PREVIEW_VOICE"
        const val ACTION_PREVIEW = "id.barraprima.barrapos.PREVIEW_CHIME"
        const val ACTION_TEST = "id.barraprima.barrapos.TEST_SOUND"
        const val ACTION_RECONNECT = "id.barraprima.barrapos.RECONNECT"
        private const val CH_SERVICE = "service"
        private const val CH_PAYMENT = "payments"
        private const val NOTIF_SERVICE = 1
        private const val HEALTH_EVERY_MS = 5 * 60_000L

        fun start(context: Context, action: String? = null, amount: Long = 0, chime: String? = null) {
            val i = Intent(context, SoundboxService::class.java).setAction(action).putExtra("amount", amount).putExtra("chime", chime)
            context.startForegroundService(i)
        }

        fun stop(context: Context) {
            context.stopService(Intent(context, SoundboxService::class.java))
        }
    }
}
