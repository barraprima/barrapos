package id.barraprima.barrapos

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Starts the soundbox after a reboot or an app update. */
class BootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (Store(context).paired) SoundboxService.start(context)
    }
}
