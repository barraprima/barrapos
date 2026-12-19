package id.barraprima.barrapos

import org.junit.Assert.assertEquals
import org.junit.Test

class TerbilangTest {
    @Test
    fun spellsRupiah() {
        assertEquals("dua puluh lima ribu", Terbilang.of(25000))
        assertEquals("seribu", Terbilang.of(1000))
        assertEquals("sebelas ribu", Terbilang.of(11000))
        assertEquals("lima belas ribu lima ratus", Terbilang.of(15500))
        assertEquals("seratus ribu", Terbilang.of(100000))
        assertEquals("satu juta dua ratus lima puluh ribu", Terbilang.of(1250000))
        assertEquals("sepuluh juta", Terbilang.of(10000000))
        assertEquals("seratus sebelas ribu seratus sebelas", Terbilang.of(111111))
    }
}
