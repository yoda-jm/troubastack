package com.troubastack.shared.join

import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class EmailLoginTest {
    @Test fun a_request_is_reused_for_a_minute_for_its_own_address_and_server() {
        val memory = EmailRequestMemory()
        val r = EmailRequest("https://h", "ann@example.org", "id1", sentAtMs = 1_000)
        assertNull(memory.recent("https://h", "ann@example.org", 1_000))
        memory.keep(r)
        assertEquals(r, memory.recent("https://h", "ann@example.org", 60_999))
        assertNull(memory.recent("https://h", "ann@example.org", 61_000), "the server sends again")
        assertNull(memory.recent("https://h", "bob@example.org", 2_000))
        assertNull(memory.recent("https://o", "ann@example.org", 2_000))
        assertNull(memory.recent("https://h", "ann@example.org", 500), "the clock went back")
        memory.clear()
        assertNull(memory.recent("https://h", "ann@example.org", 2_000))
    }

    @Test fun seconds_until_the_next_email() {
        val r = EmailRequest("https://h", "ann@example.org", "id1", sentAtMs = 1_000)
        assertEquals(60, r.secondsUntilResend(1_000))
        assertEquals(1, r.secondsUntilResend(60_999))
        assertEquals(0, r.secondsUntilResend(61_000))
        assertEquals(60, r.secondsUntilResend(0), "the clock went back")
    }

    @Test fun register_refusals() {
        assertEquals(EmailRegisterOutcome.NameTaken, emailRegisterRefusal(409))
        assertEquals(EmailRegisterOutcome.Busy, emailRegisterRefusal(429))
        assertEquals(EmailRegisterOutcome.Failed(404), emailRegisterRefusal(404))
    }

    @Test fun link_preview() {
        assertEquals(EmailLinkPreview.Ready("ann"), emailLinkPreview(200, "ann"))
        assertEquals(EmailLinkPreview.Gone, emailLinkPreview(404, null))
        assertEquals(EmailLinkPreview.Failed(200), emailLinkPreview(200, ""))
        assertEquals(EmailLinkPreview.Failed(502), emailLinkPreview(502, null))
    }

    @Test fun login_outcome() {
        assertEquals(EmailLoginOutcome.SignedIn("ann", "/join/x"), emailLoginOutcome(200, "ann", "/join/x"))
        assertEquals(EmailLoginOutcome.SignedIn("ann", ""), emailLoginOutcome(200, "ann", null))
        assertEquals(EmailLoginOutcome.Refused, emailLoginOutcome(401, null, null))
        assertEquals(EmailLoginOutcome.Refused, emailLoginOutcome(404, null, null))
        assertEquals(EmailLoginOutcome.Failed(0), emailLoginOutcome(0, null, null))
    }

    @Test fun a_shown_username_cannot_take_over_the_sentence() {
        assertEquals("ann", shownUsername("ann"))
        assertEquals("ann? Yes", shownUsername("ann?\n\u202E Yes\u200B"))
        assertEquals("a".repeat(40) + "…", shownUsername("a".repeat(500)))
    }
}
