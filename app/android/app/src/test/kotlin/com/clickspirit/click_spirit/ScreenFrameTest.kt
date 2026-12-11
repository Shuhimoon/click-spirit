package com.clickspirit.click_spirit

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test

class ScreenFrameTest {
    @Test
    fun headerIsTwelveBigEndianBytes() {
        val frame = ScreenFrame.pack(2, 1, 8, ByteArray(8) { it.toByte() })
        assertEquals(ScreenFrame.HEADER_SIZE + 8, frame.size)
        assertArrayEquals(
            byteArrayOf(0, 0, 0, 2, 0, 0, 0, 1, 0, 0, 0, 8),
            frame.copyOfRange(0, ScreenFrame.HEADER_SIZE),
        )
        assertArrayEquals(ByteArray(8) { it.toByte() }, frame.copyOfRange(ScreenFrame.HEADER_SIZE, frame.size))
    }

    @Test
    fun headerRoundTrips() {
        val frame = ScreenFrame.pack(1080, 3, 4352, ByteArray(4352 * 3))
        assertEquals(Triple(1080, 3, 4352), ScreenFrame.header(frame))
    }

    @Test
    fun strideMayHavePadding() {
        assertNull(ScreenFrame.check(3, 2, 16))
        val frame = ScreenFrame.pack(3, 2, 16, ByteArray(32))
        assertEquals(ScreenFrame.HEADER_SIZE + 32, frame.size)
    }

    @Test
    fun badSizesAreRejected() {
        assertNotNull(ScreenFrame.check(0, 10, 0))
        assertNotNull(ScreenFrame.check(10, -1, 40))
        assertNotNull(ScreenFrame.check(10, 10, 39))
        assertNotNull(ScreenFrame.check(1 shl 16, 1, 1 shl 18))
        assertThrows(IllegalArgumentException::class.java) { ScreenFrame.allocate(10, 10, 20) }
    }

    @Test
    fun pixelCountMustMatch() {
        assertThrows(IllegalArgumentException::class.java) { ScreenFrame.pack(2, 2, 8, ByteArray(15)) }
    }

    @Test
    fun shortFramesHaveNoHeader() {
        assertThrows(IllegalArgumentException::class.java) { ScreenFrame.header(ByteArray(11)) }
    }
}
