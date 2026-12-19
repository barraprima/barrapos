package id.barraprima.barrapos

/** Spells a rupiah amount in Indonesian: 25000 -> "dua puluh lima ribu". */
object NumberWords {
    private val ones = arrayOf(
        "", "satu", "dua", "tiga", "empat", "lima", "enam", "tujuh", "delapan", "sembilan",
        "sepuluh", "sebelas",
    )

    fun of(n: Long): String = if (n == 0L) "nol" else words(n).trim().replace(Regex("\\s+"), " ")

    private fun words(n: Long): String = when {
        n < 12 -> ones[n.toInt()]
        n < 20 -> words(n - 10) + " belas"
        n < 100 -> words(n / 10) + " puluh " + words(n % 10)
        n < 200 -> "seratus " + words(n - 100)
        n < 1_000 -> words(n / 100) + " ratus " + words(n % 100)
        n < 2_000 -> "seribu " + words(n - 1_000)
        n < 1_000_000 -> words(n / 1_000) + " ribu " + words(n % 1_000)
        n < 1_000_000_000 -> words(n / 1_000_000) + " juta " + words(n % 1_000_000)
        else -> words(n / 1_000_000_000) + " miliar " + words(n % 1_000_000_000)
    }
}
