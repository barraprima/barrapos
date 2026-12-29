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
class Announcer(context: Context, private val store: Store) : TextToSpeech.OnInitListener {
    private val audio = context.getSystemService(Context.AUDIO_SERVICE) as AudioManager
    private val tts = TextToSpeech(context.applicationContext, this)
    private var defaultVoice: android.speech.tts.Voice? = null
    private var voices = emptyMap<String, android.speech.tts.Voice>()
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
        defaultVoice = tts.voice
        voices = tts.voices.orEmpty().filter {
            it.locale.language == id.language && !it.isNetworkConnectionRequired &&
                TextToSpeech.Engine.KEY_FEATURE_NOT_INSTALLED !in it.features.orEmpty()
        }.associateBy { it.name }
        Bridge.voices = voices.keys.sorted()
        Bridge.emit(mapOf("type" to "voices", "voices" to Bridge.voices))
        Log.i(TAG, "Offline Indonesian voices: ${voices.size}")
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
    fun announcePayment(amount: Long, speak: Boolean, chimeId: String) {
        chime(chimeId)
        if (speak) say("Pembayaran diterima, ${NumberWords.of(amount)} rupiah")
    }

    // A sample must never sound like confirmation of an actual sale.
    fun previewVoice() = synchronized(this) {
        if (!tts.isSpeaking && pending.isEmpty()) say("Contoh suara, ${NumberWords.of(25000)} rupiah")
    }

    private fun say(text: String) = synchronized(this) {
        if (ready) speakNow(text) else pending.addLast(text)
    }

    private fun speakNow(text: String) {
        val (pitch, speed) = styles[store.speechStyle] ?: styles.getValue("normal")
        val voice = voices[store.voice] ?: defaultVoice
        if (voice != null && voice != tts.voice) tts.setVoice(voice)
        tts.setPitch(pitch)
        tts.setSpeechRate(speed)
        audio.requestAudioFocus(focus)
        val params = Bundle().apply { putInt(TextToSpeech.Engine.KEY_PARAM_STREAM, AudioManager.STREAM_MUSIC) }
        tts.speak(text, TextToSpeech.QUEUE_ADD, params, UUID.randomUUID().toString())
    }

    fun chime(id: String) {
        try {
            val tone = ToneGenerator(AudioManager.STREAM_MUSIC, 90)
            try {
                tone.startTone(tones[id] ?: ToneGenerator.TONE_PROP_ACK, 250)
                Thread.sleep(300)
            } finally {
                tone.release()
            }
        } catch (e: RuntimeException) {
            Log.w(TAG, "chime failed", e)
        }
    }

    private fun release() {
        if (!tts.isSpeaking) audio.abandonAudioFocusRequest(focus)
    }

    fun shutdown() = tts.shutdown()

    companion object {
        const val TAG = "BarraAnnouncer"
        // Pitch and rate multipliers applied after selecting the voice.
        val styles = mapOf(
            "normal" to (1f to 1f),
            "calm" to (0.85f to 0.86f),
            "bright" to (1.15f to 1.06f),
            "quick" to (1f to 1.25f),
            "boss" to (0.72f to 0.92f)
        )
        val tones = mapOf(
            "classic" to ToneGenerator.TONE_PROP_ACK,
            "short" to ToneGenerator.TONE_PROP_BEEP,
            "double" to ToneGenerator.TONE_PROP_BEEP2
        )
    }
}
