package id.barraprima.barrapos

import android.Manifest
import android.annotation.SuppressLint
import android.bluetooth.BluetoothManager
import android.content.Context
import android.content.pm.PackageManager
import android.os.Build
import androidx.core.content.ContextCompat
import java.io.IOException
import java.text.Normalizer
import java.util.UUID

/**
 * Bluetooth thermal printer (SPP + ESC/POS). Printing runs on the phone;
 * a failed print never blocks a payment.
 */
class Printer(private val context: Context) {
    private val prefs = context.getSharedPreferences("barrapos_printer", Context.MODE_PRIVATE)

    val address: String get() = prefs.getString("address", "") ?: ""
    val name: String get() = prefs.getString("name", "") ?: ""
    val width: Int get() = prefs.getInt("width", 32)

    fun save(address: String, name: String, width: Int) {
        prefs.edit().putString("address", address).putString("name", name).putInt("width", width).apply()
    }

    fun hasPermission(): Boolean = Build.VERSION.SDK_INT < 31 ||
        ContextCompat.checkSelfPermission(context, Manifest.permission.BLUETOOTH_CONNECT) == PackageManager.PERMISSION_GRANTED

    @SuppressLint("MissingPermission")
    fun bonded(): List<Map<String, String>> {
        if (!hasPermission()) throw SecurityException("bluetooth permission")
        val adapter = (context.getSystemService(Context.BLUETOOTH_SERVICE) as BluetoothManager).adapter
            ?: throw IOException("no bluetooth")
        if (!adapter.isEnabled) throw IOException("bluetooth off")
        return adapter.bondedDevices.map { mapOf("address" to it.address, "name" to (it.name ?: it.address)) }
    }

    /** Prints text lines, then feeds and cuts. Blocking: call off the main thread. */
    @SuppressLint("MissingPermission")
    fun print(lines: List<String>) {
        if (address.isEmpty()) throw IOException("no printer")
        if (!hasPermission()) throw SecurityException("bluetooth permission")
        val adapter = (context.getSystemService(Context.BLUETOOTH_SERVICE) as BluetoothManager).adapter
            ?: throw IOException("no bluetooth")
        adapter.cancelDiscovery()
        val socket = adapter.getRemoteDevice(address).createRfcommSocketToServiceRecord(SPP)
        socket.use { s ->
            s.connect()
            val out = s.outputStream
            out.write(byteArrayOf(0x1B, 0x40))            // init
            out.write(byteArrayOf(0x1B, 0x74, 0x00))      // code page PC437
            for (l in lines) {
                out.write(ascii(l).toByteArray(Charsets.US_ASCII))
                out.write(0x0A)
            }
            out.write(byteArrayOf(0x1B, 0x64, 0x04))      // feed 4 lines
            out.write(byteArrayOf(0x1D, 0x56, 0x42, 0x00)) // partial cut (ignored by printers without a cutter)
            out.flush()
            Thread.sleep(300) // let the printer drain before closing
        }
    }

    /** Thermal printers are ASCII: drop accents, replace the rest. */
    private fun ascii(s: String): String =
        Normalizer.normalize(s, Normalizer.Form.NFD).replace(Regex("\\p{M}"), "")
            .map { if (it.code in 32..126) it else '?' }.joinToString("")

    companion object {
        val SPP: UUID = UUID.fromString("00001101-0000-1000-8000-00805F9B34FB")
    }
}
