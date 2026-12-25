package com.troubastack.app

import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.runComposeUiTest
import com.troubastack.shared.seams.PlainCodec
import com.troubastack.shared.seams.SESSION_COOKIE_KEY
import com.troubastack.shared.seams.SESSION_ORIGIN_KEY
import com.troubastack.shared.seams.Storage
import java.net.InetAddress
import java.net.ServerSocket
import java.nio.file.Files
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/** T213 — signing in by email in the app, against a loopback server that speaks the real routes' shapes. */
@OptIn(ExperimentalTestApi::class)
class EmailLoginUiTest {
    private class Core {
        private val socket = ServerSocket(0, 0, InetAddress.getLoopbackAddress())
        val origin = "http://127.0.0.1:${socket.localPort}"
        val calls = CopyOnWriteArrayList<String>()
        @Volatile var offered = true
        @Volatile var passwords = true
        @Volatile var registered = ""
        @Volatile var methodsDown = false
        @Volatile var linkGone = false
        @Volatile var next = ""

        private fun answer(line: String, type: String, body: String): Triple<Int, String, String> {
            val session = "Set-Cookie: trouba_session=new; Path=/; HttpOnly\r\n"
            val who = """{"user":{"id":"u","username":"ann"},"emailVerified":true,"next":"$next"}"""
            return when {
                line == "GET /api/version" -> Triple(200, "", """{"product":"troubastack","apiVersion":1,"version":"x"}""")
                line == "GET /api/auth/methods" && methodsDown -> Triple(503, "", "{}")
                line == "GET /api/auth/methods" -> Triple(200, "", """{"password":$passwords,"email":$offered}""")
                (line == "POST /api/auth/login" || line == "POST /api/auth/register") && !passwords -> Triple(403, "", "{}")
                line == "POST /api/auth/login" -> if ("right" in body) Triple(200, session, who) else Triple(401, "", "{}")
                line == "POST /api/auth/email/register" ->
                    if ("taken" in body) Triple(409, "", "{}") else { registered = body; Triple(202, "", """{"requestId":"r1","expiresInSeconds":900}""") }
                line == "POST /api/auth/email/request" -> Triple(202, "", """{"requestId":"r1","expiresInSeconds":900}""")
                line.startsWith("POST /api/auth/email/") && type != "application/json" -> Triple(415, "", """{"error":"x"}""")
                line == "POST /api/auth/email/verify" ->
                    if ("r1" in body && "1234 5678" in body) Triple(200, session, who) else Triple(401, "", """{"error":"x"}""")
                "/api/auth/email/link/" in line && linkGone -> Triple(404, "", """{"error":"x"}""")
                line == "GET /api/auth/email/link/tok" -> Triple(200, "", """{"username":"ann","displayName":"Ann"}""")
                line == "POST /api/auth/email/link/tok" -> Triple(200, session, who)
                line == "GET /api/invite-links/inv" -> Triple(200, "", """{"band":{"id":"b","name":"The Band"},"role":"member","valid":true}""")
                else -> Triple(404, "", "{}")
            }
        }

        init {
            Thread {
                while (!socket.isClosed) {
                    val s = runCatching { socket.accept() }.getOrNull() ?: break
                    Thread {
                        runCatching {
                            s.use { sock ->
                                val r = sock.getInputStream().bufferedReader()
                                val line = (r.readLine() ?: "").substringBeforeLast(' ')
                                val head = generateSequence { r.readLine()?.takeIf { it.isNotEmpty() } }.toList()
                                fun header(n: String) = head.firstOrNull { it.startsWith("$n:", ignoreCase = true) }?.substringAfter(':')?.trim().orEmpty()
                                val body = CharArray(header("Content-Length").toIntOrNull() ?: 0).also { var n = 0; while (n < it.size) n += r.read(it, n, it.size - n) }
                                calls += line
                                val (code, extra, text) = answer(line, header("Content-Type").substringBefore(';'), String(body))
                                sock.getOutputStream().apply {
                                    write("HTTP/1.0 $code X\r\nContent-Type: application/json\r\n${extra}Content-Length: ${text.length}\r\n\r\n$text".toByteArray()); flush()
                                }
                            }
                        }
                    }.apply { isDaemon = true; start() }
                }
            }.apply { isDaemon = true; start() }
        }
        fun close() = socket.close()
    }

    private val core = Core()
    @AfterTest fun close() = core.close()

    private val storage = Storage(Files.createTempDirectory("emaillogin").toFile(), PlainCodec)
    private val transport = HttpTransport(storage, defaultServerUrl = null, clearWebCookies = { _, _ -> })

    private fun ComposeUiTest.waitFor(text: String) =
        waitUntil(timeoutMillis = 10_000) { onAllNodesWithText(text, substring = true).fetchSemanticsNodes().isNotEmpty() }
    private fun ComposeUiTest.press(text: String) = onAllNodesWithText(text).onLast().performScrollTo().performClick() // last: "Sign in" is a tab too
    private fun ComposeUiTest.type(label: String, text: String) = onNode(hasSetTextAction() and hasText(label)).performTextInput(text)

    @Test
    fun connect_signsInWithTheCode() = runComposeUiTest {
        storage.putSecret("coreUrl", core.origin)
        var closed = 0
        setContent { ConnectDialog(storage, transport, onClose = { closed++ }) }
        waitFor("Email me a login link")
        press("Email me a login link")
        type("Email", "ann@example.org")
        press("Email me a login link")
        waitFor("If ann@example.org is confirmed on an account")
        type("Code from the email", "0000")
        press("Sign in")
        waitFor("This code is wrong or no longer valid.")
        // The same address again within the minute: the first request must be kept, and no second one made.
        press("Use another address")
        press("Use my password")
        press("Email me a login link")
        type("Email", "ann@example.org")
        press("Email me a login link")
        waitFor("If ann@example.org is confirmed on an account")
        assertEquals(1, core.calls.count { it == "POST /api/auth/email/request" })
        type("Code from the email", "1234 5678")
        press("Sign in")
        waitUntil(timeoutMillis = 10_000) { closed == 1 }
        assertEquals("trouba_session=new", storage.getSecret(SESSION_COOKIE_KEY))
        assertEquals(core.origin, storage.getSecret(SESSION_ORIGIN_KEY))
        assertEquals("ann", storage.getSecret(LAST_USERNAME_KEY))
    }

    @Test
    fun connect_showsNothingWhenTheServerDoesNotOfferIt() = runComposeUiTest {
        core.offered = false
        storage.putSecret("coreUrl", core.origin)
        setContent { ConnectDialog(storage, transport, onClose = {}) }
        waitUntil(timeoutMillis = 10_000) { "GET /api/auth/methods" in core.calls }
        waitForIdle()
        onNodeWithText("Email me a login link").assertDoesNotExist()
    }

    @Test
    fun connect_asksNoServerBeforeOneIsChosen() = runComposeUiTest {
        // TEETH: asking the platform's starting address would contact a server nobody chose.
        val fresh = HttpTransport(storage, defaultServerUrl = core.origin, clearWebCookies = { _, _ -> })
        setContent { ConnectDialog(storage, fresh, onClose = {}) }
        onNodeWithText(core.origin, useUnmergedTree = true).assertExists()
        waitForIdle(); Thread.sleep(300)
        assertTrue(core.calls.isEmpty(), "${core.calls}")
    }

    @Test
    fun aLinkForAnotherServer_isConfirmed_thenNamesTheAccount_andLeavesTheOldSessionUntilThen() = runComposeUiTest {
        storage.putSecret("coreUrl", "http://old.example"); storage.putSecret(SESSION_ORIGIN_KEY, "http://old.example"); storage.putSecret(SESSION_COOKIE_KEY, "s=old")
        setContent { JoinDialog("${core.origin}/login-email/tok", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("This login link is for a different server.")
        assertTrue(core.calls.isEmpty(), "nothing is asked of a server before the person agrees: ${core.calls}")
        press("Continue")
        waitFor("Sign in as @ann")
        assertEquals("s=old", storage.getSecret(SESSION_COOKIE_KEY), "looking must not sign out")
        press("Sign in as @ann")
        waitFor("You're signed in as @ann.")
        assertEquals("trouba_session=new", storage.getSecret(SESSION_COOKIE_KEY))
        assertEquals(core.origin, storage.getSecret(SESSION_ORIGIN_KEY))
    }

    @Test
    fun aLoginAskedFromAnInvite_goesOnWithIt() = runComposeUiTest {
        core.next = "/join/inv"
        storage.putSecret("coreUrl", core.origin); storage.putSecret(SESSION_ORIGIN_KEY, core.origin)
        setContent { JoinDialog("${core.origin}/login-email/tok", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("Sign in as @ann")
        press("Sign in as @ann")
        waitFor("The Band")
        onNodeWithText("Join").assertExists()
    }

    @Test
    fun anInviteToAnotherServer_keepsTheOldSessionUntilSignedInThere() = runComposeUiTest {
        storage.putSecret("coreUrl", "http://old.example"); storage.putSecret(SESSION_ORIGIN_KEY, "http://old.example"); storage.putSecret(SESSION_COOKIE_KEY, "s=old")
        storage.putSecret(LAST_USERNAME_KEY, "oldname")
        setContent { JoinDialog("${core.origin}/join/inv", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("Continue"); press("Continue")
        waitFor("New here? Create an account")
        onNodeWithText("oldname").assertDoesNotExist()
        type("Username", "ann"); type("Password", "wrong"); press("Sign in")
        waitFor("Wrong username or password")
        assertEquals("s=old", storage.getSecret(SESSION_COOKIE_KEY), "trying must not sign out")
        assertEquals("http://old.example", storage.getSecret("coreUrl"))
        type("Password", "right"); press("Sign in") // typed before what is there: contains "right"
        waitFor("The Band")
        assertEquals("trouba_session=new", storage.getSecret(SESSION_COOKIE_KEY))
        assertEquals(core.origin, storage.getSecret("coreUrl"))
    }

    @Test
    fun anInviteToMyOwnServer_afterSigningOut_doesNotCallItUnknown() = runComposeUiTest {
        storage.putSecret("coreUrl", core.origin)
        setContent { JoinDialog("${core.origin}/join/inv", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("is for the server you signed out of.")
    }

    @Test
    fun aUsedLink_saysSo() = runComposeUiTest {
        core.linkGone = true
        storage.putSecret("coreUrl", core.origin); storage.putSecret(SESSION_ORIGIN_KEY, core.origin)
        setContent { JoinDialog("${core.origin}/login-email/tok", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("This login link has expired or was already used.")
    }

    @Test
    fun connect_toAServerWithoutPasswords_startsWithTheEmail() = runComposeUiTest {
        core.passwords = false
        storage.putSecret("coreUrl", core.origin)
        var closed = 0
        setContent { ConnectDialog(storage, transport, onClose = { closed++ }) }
        waitFor("Email me a login link")
        onNodeWithText("Password").assertDoesNotExist()
        onNodeWithText("Use my password").assertDoesNotExist()
        onNodeWithText("Create an account in your browser ↗").assertExists()
        onNodeWithText("ask the person who runs this server", substring = true).assertExists()
        type("Email", "ann@example.org"); press("Email me a login link")
        waitFor("Code from the email")
        onNodeWithText("ask the person who runs this server", substring = true).assertExists()
        onNodeWithText("Use my password").assertDoesNotExist()
        type("Code from the email", "1234 5678"); press("Sign in")
        waitUntil(timeoutMillis = 10_000) { closed == 1 }
        assertEquals("trouba_session=new", storage.getSecret(SESSION_COOKIE_KEY))
    }

    @Test
    fun anInvitedNewcomer_registersByEmail_andGoesOnWithTheInvite() = runComposeUiTest {
        core.passwords = false
        storage.putSecret("coreUrl", core.origin); storage.putSecret(SESSION_ORIGIN_KEY, core.origin)
        setContent { JoinDialog("${core.origin}/join/inv", storage, transport, onClose = {}, onJoined = {}) }
        waitFor("Email me a login link")
        onNodeWithText("Password").assertDoesNotExist()
        press("New here? Create an account")
        type("Username", "taken"); type("Display name", "Ann"); type("Email", "ann@example.org"); press("Email me a code")
        waitFor("That name is taken")
        onNode(hasSetTextAction() and hasText("Username")).performTextReplacement("ann")
        press("Email me a code")
        waitFor("to create the account @ann")
        assertTrue(""""username":"ann","displayName":"Ann","email":"ann@example.org","next":"/join/inv"""" in core.registered, core.registered)
        // Another name for the same address within the minute: the server would send nothing, and the code be useless.
        press("Back")
        onNode(hasSetTextAction() and hasText("Username")).performTextReplacement("anna"); press("Email me a code")
        waitFor("s before asking for another email.")
        onNode(hasSetTextAction() and hasText("Username")).performTextReplacement("ann"); press("Email me a code")
        waitFor("to create the account @ann")
        assertEquals(2, core.calls.count { it == "POST /api/auth/email/register" })
        type("Code from the email", "1234 5678"); press("Create account")
        waitFor("The Band")
    }

    @Test
    fun aServerWithNeitherPasswordsNorEmails_saysSo() = runComposeUiTest {
        core.passwords = false; core.offered = false
        storage.putSecret("coreUrl", core.origin)
        setContent { ConnectDialog(storage, transport, onClose = {}) }
        waitFor("nobody can sign in")
        onNodeWithText("Password").assertDoesNotExist()
        // It says where the link goes: that tab must exist and take it.
        onNodeWithText("Invite tab", substring = true).assertExists()
        press("Invite")
        onNodeWithText("Paste invite link").assertExists()
    }

    @Test
    fun connect_whenTheFirstAnswerWasLost_asksAgainAfterARefusal() = runComposeUiTest {
        core.passwords = false; core.methodsDown = true
        storage.putSecret("coreUrl", core.origin)
        setContent { ConnectDialog(storage, transport, onClose = {}) }
        waitUntil(timeoutMillis = 10_000) { "GET /api/auth/methods" in core.calls }
        core.methodsDown = false
        type("Username", "ann"); type("Password", "right"); press("Connect")
        waitFor("Email me a login link")
        onNodeWithText("Password").assertDoesNotExist()
    }

    @Test
    fun join_whenTheFirstAnswerWasLost_asksAgainAfterARefusal() = runComposeUiTest {
        core.passwords = false; core.methodsDown = true
        storage.putSecret("coreUrl", core.origin); storage.putSecret(SESSION_ORIGIN_KEY, core.origin)
        setContent { JoinDialog("${core.origin}/join/inv", storage, transport, onClose = {}, onJoined = {}) }
        waitUntil(timeoutMillis = 10_000) { "GET /api/auth/methods" in core.calls }
        waitFor("New here? Create an account")
        press("New here? Create an account")
        core.methodsDown = false
        type("Username", "ann"); type("Display name", "Ann"); type("Password", "right-password"); press("Create account")
        waitFor("Email me a code")
        onNodeWithText("Password").assertDoesNotExist()
        press("Have an account? Sign in")
        waitFor("Email me a login link")
    }

    @Test
    fun aRefusedPassword_keepsTheFormAndTheEmailChoice_whenTheServerDoesNotAnswerAgain() = runComposeUiTest {
        storage.putSecret("coreUrl", core.origin)
        setContent { ConnectDialog(storage, transport, onClose = {}) }
        waitFor("Email me a login link")
        core.methodsDown = true
        type("Username", "ann"); type("Password", "wrong"); press("Connect")
        waitFor("Wrong username or password")
        waitUntil(timeoutMillis = 10_000) { core.calls.count { it == "GET /api/auth/methods" } == 2 }
        Thread.sleep(500); waitForIdle() // the server counts the call before it answers: let the app take the answer
        onNodeWithText("Email me a login link").assertExists()
    }
}
