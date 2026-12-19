package id.barraprima.barrapos

import android.content.Context
import android.media.AudioAttributes
import android.media.AudioFocusRequest
import android.media.AudioManager
import android.media.ToneGenerator
import android.os.Bundle
import android.speech.tts.TextToSpeech
import android.speech.tts.UtteranceProgressListener
import android.util.Log
import java.util.Locale
import java.util.UUID

/**
 * Plays a chime and speaks the amount on the media stream. Utterances are
 * queued, so payments arriving together are spoken one after another.
 */
class Announcer(context: Context) : TextToSpeech.OnInitListener {
    private val audio = context.getSystemService(Context.AUDIO_SERVICE) as AudioManager
    private val tts = TextToSpeech(context.applicationContext, this)
    private var ready = false
    private val pending = ArrayDeque<String>()
    private val attrs = AudioAttributes.Builder()
        .setUsage(AudioAttributes.USAGE_MEDIA)
        .setContentType(AudioAttributes.CONTENT_TYPE_SPEECH)
        .build()
    private val focus = AudioFocusRequest.Builder(AudioManager.AUDIOFOCUS_GAIN_TRANSIENT_MAY_DUCK)
        .setAudioAttributes(attrs).build()

    override fun onInit(status: Int) {
        if (status != TextToSpeech.SUCCESS) {
            Log.e(TAG, "TextToSpeech init failed: $status")
            return
        }
        val id = Locale.forLanguageTag("id-ID")
        if (tts.setLanguage(id) < TextToSpeech.LANG_AVAILABLE) {
            Log.w(TAG, "Indonesian voice missing; using the default voice")
        }
        tts.setAudioAttributes(attrs)
        tts.setOnUtteranceProgressListener(object : UtteranceProgressListener() {
            override fun onStart(utteranceId: String?) {}
            override fun onDone(utteranceId: String?) { release() }
            @Deprecated("Deprecated in Java")
            override fun onError(utteranceId: String?) { release() }
        })
        synchronized(this) {
            ready = true
            while (pending.isNotEmpty()) speakNow(pending.removeFirst())
        }
    }

    val hasIndonesianVoice: Boolean
        get() = ready && tts.isLanguageAvailable(Locale.forLanguageTag("id-ID")) >= TextToSpeech.LANG_AVAILABLE

    /** "Pembayaran diterima, dua puluh lima ribu rupiah". */
    fun announcePayment(amount: Long, speak: Boolean) {
        chime()
        if (speak) say("Pembayaran diterima, ${NumberWords.of(amount)} rupiah")
    }

    fun say(text: String) = synchronized(this) {
        if (ready) speakNow(text) else pending.addLast(text)
    }

    private fun speakNow(text: String) {
        audio.requestAudioFocus(focus)
        val params = Bundle().apply { putInt(TextToSpeech.Engine.KEY_PARAM_STREAM, AudioManager.STREAM_MUSIC) }
        tts.speak(text, TextToSpeech.QUEUE_ADD, params, UUID.randomUUID().toString())
    }

    private fun chime() {
        try {
            val tone = ToneGenerator(AudioManager.STREAM_MUSIC, 90)
            tone.startTone(ToneGenerator.TONE_PROP_ACK, 250)
            Thread.sleep(300)
            tone.release()
        } catch (e: RuntimeException) {
            Log.w(TAG, "chime failed", e)
        }
    }

    private fun release() {
        if (!tts.isSpeaking) audio.abandonAudioFocusRequest(focus)
    }

    fun shutdown() = tts.shutdown()

    companion object { const val TAG = "BarraAnnouncer" }
}
