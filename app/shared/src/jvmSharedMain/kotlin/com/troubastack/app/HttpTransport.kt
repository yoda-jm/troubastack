package com.troubastack.app

import com.troubastack.shared.bundle.AvailableConcert
import com.troubastack.shared.bundle.AvailableConcerts
import com.troubastack.shared.distribution.BakeProgress
import com.troubastack.shared.distribution.ManifestTransport
import com.troubastack.shared.distribution.originOf
import com.troubastack.shared.home.bandLabel
import com.troubastack.shared.join.AcceptOutcome
import com.troubastack.shared.join.EmailLinkPreview
import com.troubastack.shared.join.EmailLoginOutcome
import com.troubastack.shared.join.EmailRegisterOutcome
import com.troubastack.shared.join.EmailRequest
import com.troubastack.shared.join.EmailRequestMemory
import com.troubastack.shared.join.LoginMethods
import com.troubastack.shared.join.NewAccount
import com.troubastack.shared.join.PreviewResult
import com.troubastack.shared.join.RegisterOutcome
import com.troubastack.shared.join.ServerIdentity
import com.troubastack.shared.join.acceptOutcome
import com.troubastack.shared.join.emailLinkPreview
import com.troubastack.shared.join.emailLoginOutcome
import com.troubastack.shared.join.emailRegisterRefusal
import com.troubastack.shared.join.previewOutcome
import com.troubastack.shared.join.registerOutcome
import com.troubastack.shared.join.secondsUntilResend
import com.troubastack.shared.join.serverIdentity
import com.troubastack.shared.seams.SESSION_COOKIE_KEY
import com.troubastack.shared.seams.SESSION_ORIGIN_KEY
import com.troubastack.shared.seams.Storage
import com.troubastack.shared.seams.clearSession
import io.ktor.client.HttpClient
import io.ktor.client.call.body
import io.ktor.client.engine.okhttp.OkHttp
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.contentnegotiation.ContentNegotiation
import io.ktor.client.request.delete
import io.ktor.client.request.forms.MultiPartFormDataContent
import io.ktor.client.request.forms.formData
import io.ktor.client.request.get
import io.ktor.client.request.header
import io.ktor.client.request.post
import io.ktor.client.request.prepareGet
import io.ktor.client.request.put
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsChannel
import io.ktor.http.ContentType
import io.ktor.http.Headers
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.http.contentType
import io.ktor.http.isSuccess
import io.ktor.serialization.kotlinx.json.json
import io.ktor.utils.io.readAvailable
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import java.io.File

private const val CORE_URL_KEY = "coreUrl"                       // shared with A06's Edit screen
/**
 * WIN03 — the server the app talks to: the saved one, else the platform's starting default (AppPlatform.defaultServerUrl:
 * Android's emulator alias for its host); null when there is neither, and then nothing is contacted (the desktop before
 * any server is set: no request may go to 10.0.2.2, which on a 10.x LAN is somebody's machine).
 */
internal fun resolveServerUrl(saved: String?, platformDefault: String?): String? =
    (saved?.takeIf { it.isNotBlank() } ?: platformDefault)?.trimEnd('/')
// A41: the last username, remembered so Sign in after a Disconnect needs only a password. Like the
// server address it's not a secret and survives sign-out; but it belongs to a server, so it's cleared
// when the origin changes (below). Package-visible so ConnectScreen seeds + persists it.
internal const val LAST_USERNAME_KEY = "lastUsername"
// A38: SESSION_COOKIE_KEY / SESSION_ORIGIN_KEY + clearSession() moved to shared seams/Session.kt so the
// sign-out storage half is unit-tested (the I12 promise). The cookie is a bare name=value and the
// server URL is user-editable, so it stays BOUND to its issuing origin (SESSION_ORIGIN_KEY) and is only
// ever replayed to a matching one — otherwise logging into A then pointing at B would leak A's session.

/** The logged-in member as the app needs it for P205 identity (id → roster auto-match; name/band → Home). */
data class CurrentIdentity(val userId: String, val displayName: String, val band: String)

/** A31: the outcome of a live server probe — what Home renders its identity line from (never a cached flag). */
sealed interface Presence {
    /** Server answered and the session is valid — carries the member for "Performing as <name> · <band>". */
    data class Online(val userId: String, val displayName: String, val band: String) : Presence

    /** Couldn't reach the server (timeout / connection refused / 5xx) — Home shows "Offline" (reassurance). */
    data object Unreachable : Presence

    /** Server reachable but the session is missing/expired — Home shows the "Connect to your band" invite. */
    data object Unauthorized : Presence
}

/**
 * The persisted session cookie ("name=value") IFF it was issued by [url]'s origin; else null. The
 * single guard for BOTH the ktor transport and the Edit WebView seed — a session is never handed to a
 * server other than the one that issued it. An old install with no stored origin reads as null (⇒ one
 * re-login, which records the origin).
 *
 * A47: takes [getSecret] (usually `storage::getSecret`) rather than the `expect class Storage`, so this
 * cross-origin guard — whose wrong answer silently LEAKS a session to another server — is unit-testable
 * off the device with a fake secret map.
 */
fun sessionCookieFor(getSecret: (String) -> String?, url: String): String? {
    val cookie = getSecret(SESSION_COOKIE_KEY)?.takeIf { it.isNotEmpty() } ?: return null
    val origin = getSecret(SESSION_ORIGIN_KEY).orEmpty()
    return if (origin.isNotEmpty() && origin == originOf(url)) cookie else null
}

/**
 * A98/WIN08 — seed Studio's session cookie into a web view AS THE SERVER SET IT, so Studio's own scripts cannot read
 * the session (`HttpOnly`) while the view still sends it. [cookie] is the stored `name=value` (from [sessionCookieFor]);
 * [url] is the server origin. Adds `Path=/; HttpOnly; SameSite=Lax`, and `Secure` on https. **No `Expires`:** the cookie
 * is re-seeded on every Studio open, so a session cookie in the view is enough. Both hosts (Android's `seedSessionCookie`
 * and WIN08's `Browser.setCookie`) seed through this so they match. SWT's `HttpCookie.parse` reads `HttpOnly`/`Secure`
 * (it sets no SameSite); the Android `CookieManager` keeps all three.
 */
fun sessionCookieSeed(cookie: String, url: String): String {
    val secure = if (url.trim().startsWith("https://", ignoreCase = true)) "; Secure" else ""
    return "$cookie; Path=/; HttpOnly; SameSite=Lax$secure"
}

/**
 * Call when the user changes the server URL: if the new origin differs from the session's, drop the
 * stored session AND the Studio web view's cookies ([clearWebCookies]) so nothing from the old server
 * survives against the new one. Defense-in-depth alongside [sessionCookieFor] (which already refuses a
 * cross-origin replay).
 */
fun dropSessionIfOriginChanged(storage: Storage, newUrl: String, clearWebCookies: (oldOrigin: String?, cookieName: String?) -> Unit) {
    if (originOf(newUrl) != storage.getSecret(SESSION_ORIGIN_KEY).orEmpty()) {
        val oldOrigin = storage.getSecret(SESSION_ORIGIN_KEY)                               // S2.3: capture BEFORE clearing
        val cookieName = storage.getSecret(SESSION_COOKIE_KEY)?.substringBefore('=')?.takeIf { it.isNotEmpty() }
        clearSession(storage::putSecret)              // A38 review: consolidated onto the tested helper
        storage.putSecret(LAST_USERNAME_KEY, "")      // A41: the remembered username belongs to a server
        clearWebCookies(oldOrigin, cookieName)
    }
}

/**
 * ktor-backed [ManifestTransport] + session login (B03, I13). App DI — the concrete transport
 * `:shared`'s commonMain `UpdatesManager` depends on through the interface; NOT a seam (I15). The
 * session cookie is persisted (encrypted) via the Storage seam and replayed on every request, so a
 * Connect survives relaunch. Offline-first: with no session, [fetchManifest] returns empty (the
 * concerts list just shows local bundles; Stage never needs an account, I12).
 */
class HttpTransport(
    private val storage: Storage,
    /** WIN03 — where to start when no server is saved (AppPlatform.defaultServerUrl); null: none, nothing is contacted. */
    val defaultServerUrl: String?,
    /** Drops the Studio web view's cookies with the session. [oldOrigin] + [cookieName] are the session's values
     *  captured BEFORE it was cleared (S2.3), so the web view can target that exact cookie (WIN08 option C); Android
     *  ignores them (removeAllCookies). */
    val clearWebCookies: (oldOrigin: String?, cookieName: String?) -> Unit,
) : ManifestTransport {
    private val json = Json { ignoreUnknownKeys = true }
    private val client = HttpClient(OkHttp) {
        install(ContentNegotiation) { json(json) }
        // A39: the client had NO timeouts, so a download GET that reused a stale/dropped keep-alive
        // connection (or hit a venue-wifi stall) blocked in `readAvailable` FOREVER — the intermittent
        // "Updating…" hang the instrumented repro traced to the download (apply/import complete in
        // ~180 ms once the bytes arrive). Bound every request so a stall becomes a retryable failure,
        // never an infinite spinner. socketTimeout covers a mid-stream stall (the actual hang);
        // connectTimeout a dead host; requestTimeout is a generous overall cap for a large bundle on
        // slow-but-alive wifi. Values are conservative — a real bake bundle is < ~1 MB.
        install(HttpTimeout) {
            connectTimeoutMillis = 15_000
            socketTimeoutMillis = 30_000
            requestTimeoutMillis = 120_000
        }
        expectSuccess = false
    }
    /** The server in use, or null when none is saved and the platform has no default. */
    private val server: String? get() = resolveServerUrl(storage.getSecret(CORE_URL_KEY), defaultServerUrl)

    /** For a request: only reached with a server (every call needs a session [cookie], which needs one) or after the
     *  person typed one (Connect saves it first). */
    private val baseUrl: String get() = server ?: error("no server is set")
    private val concertBand = mutableMapOf<String, String>()  // concertId -> bandId (for download URLs)

    val isConnected: Boolean get() = cookie() != null

    // A65 — the Studio-browse launchers (LAUNCHERS ONLY, per Fable: id/name/date/venue, tap-to-open;
    // no create/rename/delete/search). Bands from GET /api/bands; concerts from GET
    // /api/bands/{id}/setlists (listSetlists → SetlistView; eventDate/venue are omitempty, so absent
    // fields default to ""). The rows carry bandId + setlistId so the tap can deep-link Studio to
    // /bands/{bandId}/setlists/{setlistId}.
    data class StudioBand(val id: String, val name: String, val isAdmin: Boolean = false)
    data class StudioConcert(
        val setlistId: String,
        val bandId: String,
        val bandName: String,
        val name: String,
        val eventDate: String, // ISO yyyy-mm-dd, or "" when the concert has none
        val venue: String,     // or "" when none
        // A83 ⟨D2⟩⟨D3⟩ — what the row's ⋯ menu needs, all from the same list call:
        val songCount: Int = 0,          // 0 ⇒ Bake disabled ("No songs yet", Studio's empty-concert guard)
        val lastBakedAt: Long? = null,   // unix seconds; non-null ⇒ the item reads "Re-bake"
        val liveUntil: String? = null,   // RFC 3339; Go's zero time "0001-01-01T00:00:00Z" means off
        val isAdmin: Boolean = false,    // the caller's role in this concert's BAND (bake / live are admin-only)
    )

    @Serializable private data class SetlistsResp(val setlists: List<SetlistRow> = emptyList())
    @Serializable private data class SetlistRow(
        val id: String = "",
        val name: String = "",
        val eventDate: String = "",
        val venue: String = "",
        val songCount: Int = 0,
        val lastBakedAt: Long? = null,
        val liveUntil: String? = null,
    )

    /** A65 — the user's bands (id + name + isAdmin), for the Bands tab. /api/bands has no role, so each
     *  band's admin flag is a follow-up GET /api/bands/{id} → myRole (a handful of bands; cheap enough).
     *  isAdmin gates the per-row "Show band QR" affordance. */
    suspend fun fetchStudioBands(): List<StudioBand> {
        val ck = cookie() ?: return emptyList()
        return runCatching {
            client.get("$baseUrl/api/bands") { header("Cookie", ck) }.body<Bands>().bands.map { b ->
                StudioBand(b.id, b.name, isAdmin = isAdminOfBand(b.id))
            }
        }.getOrDefault(emptyList())
    }

    /**
     * WIN09 — the bands as the Windows ⋮ item refreshes them: like [fetchStudioBands], but null when the server could
     * not be read (a network error or an HTTP error, for the list or any band's role), so the caller keeps the list it
     * had. Signed out is still an empty list (no cookie: the item goes). A cancelled call is rethrown, never turned
     * into an answer ([fetchStudioBands]' runCatching would make a superseded call look like "no bands").
     */
    suspend fun fetchStudioBandsOrNull(): List<StudioBand>? {
        val ck = cookie() ?: return emptyList()
        return try {
            val resp = client.get("$baseUrl/api/bands") { header("Cookie", ck) }
            if (!resp.status.isSuccess()) return null
            resp.body<Bands>().bands.map { b ->
                val role = client.get("$baseUrl/api/bands/${b.id}") { header("Cookie", ck) }
                if (!role.status.isSuccess()) return null
                StudioBand(b.id, b.name, isAdmin = role.body<BandDetail>().myRole == "admin")
            }
        } catch (e: kotlinx.coroutines.CancellationException) {
            throw e
        } catch (e: Exception) {
            null
        }
    }

    /** A65/A83 — every concert across the user's bands, with what the row menu needs. The ORDER and the band
     *  sections are decided by the pure [com.troubastack.shared.studio.groupConcerts]; the admin flag comes
     *  from the band role, fetched ONCE per band (not per concert). */
    suspend fun fetchStudioConcerts(): List<StudioConcert> {
        val ck = cookie() ?: return emptyList()
        return runCatching {
            val bands = client.get("$baseUrl/api/bands") { header("Cookie", ck) }.body<Bands>().bands
            val out = ArrayList<StudioConcert>()
            for (b in bands) {
                val resp = client.get("$baseUrl/api/bands/${b.id}/setlists") { header("Cookie", ck) }
                if (!resp.status.isSuccess()) continue
                val rows = resp.body<SetlistsResp>().setlists
                if (rows.isEmpty()) continue
                val admin = isAdminOfBand(b.id)
                rows.forEach {
                    out += StudioConcert(it.id, b.id, b.name, it.name, it.eventDate, it.venue,
                        songCount = it.songCount, lastBakedAt = it.lastBakedAt, liveUntil = it.liveUntil, isAdmin = admin)
                }
            }
            out
        }.getOrDefault(emptyList())
    }

    @Serializable private data class LiveReq(val live: Boolean)

    /** A83 ⟨D2⟩ — arm or disarm rehearsal live mode: the SAME endpoint Studio uses (P201/T132). Admin-only on
     *  the server; the menu only reflects that. True when the server accepted the change. */
    suspend fun setConcertLive(bandId: String, setlistId: String, live: Boolean): Boolean {
        val ck = cookie() ?: return false
        return runCatching {
            client.post("$baseUrl/api/bands/$bandId/setlists/$setlistId/live") {
                header("Cookie", ck)
                contentType(ContentType.Application.Json)
                setBody(LiveReq(live))
            }.status.isSuccess()
        }.getOrDefault(false)
    }

    // A65 — invite links for the room QR. The invite LOGIC stays server-side (create/list/revoke via the
    // API); the app only lists+reuses a suitable standing link and draws its QR (Fable's ruling).
    data class InviteLink(
        val id: String,
        val url: String,        // the /join/{token} URL the QR encodes
        val role: String,
        val maxUses: Int,       // 0 = unlimited (a room link wants this)
        val expiresAt: String?, // null = no expiry (a room link wants this)
        val valid: Boolean,
    ) {
        /** A room-facing QR wants a still-valid, multi-use, no-expiry link (T122's opposite default). */
        val roomSuitable: Boolean get() = valid && maxUses == 0 && expiresAt == null
    }

    @Serializable private data class InviteLinksResp(val links: List<InviteLinkJson> = emptyList())
    @Serializable private data class InviteLinkJson(
        val id: String = "",
        val url: String = "",
        val role: String = "",
        val maxUses: Int = 0,
        val expiresAt: String? = null,
        val valid: Boolean = false,
    )

    private fun InviteLinkJson.toModel() = InviteLink(id, url, role, maxUses, expiresAt, valid)

    /** A65 — list a band's invite links (admin). LIST-FIRST so the QR view can REUSE one, per Fable. */
    suspend fun fetchInviteLinks(bandId: String): List<InviteLink> {
        val ck = cookie() ?: return emptyList()
        return runCatching {
            client.get("$baseUrl/api/bands/$bandId/invite-links") { header("Cookie", ck) }
                .body<InviteLinksResp>().links.map { it.toModel() }
        }.getOrDefault(emptyList())
    }

    @Serializable private data class CreateInviteReq(val role: String, val expiresInHours: Int, val maxUses: Int)

    /** A65 — mint a STANDING room link (multi-use, no expiry) — ONLY on an explicit user action, never as
     *  a side effect (Fable: else standing links pile up unaudited). Returns null on failure. */
    suspend fun createStandingInviteLink(bandId: String, role: String = "member"): InviteLink? {
        val ck = cookie() ?: return null
        return runCatching {
            val resp = client.post("$baseUrl/api/bands/$bandId/invite-links") {
                header("Cookie", ck)
                contentType(ContentType.Application.Json)
                setBody(CreateInviteReq(role = role, expiresInHours = 0, maxUses = 0))
            }
            if (!resp.status.isSuccess()) null else resp.body<InviteLinkJson>().toModel()
        }.getOrNull()
    }

    /** A65 — is the signed-in user an ADMIN of [bandId] (band id directly)? Gates "Show band QR".
     *  (Distinct from [isBandAdmin], which takes a CONCERT id and resolves the band via bandIdFor.) */
    suspend fun isAdminOfBand(bandId: String): Boolean {
        val ck = cookie() ?: return false
        return runCatching {
            val resp = client.get("$baseUrl/api/bands/$bandId") { header("Cookie", ck) }
            resp.status.isSuccess() && resp.body<BandDetail>().myRole == "admin"
        }.getOrDefault(false)
    }

    @Serializable private data class LoginReq(val username: String, val password: String)
    @Serializable private data class Bands(val bands: List<Band> = emptyList()) {
        @Serializable data class Band(val id: String = "", val name: String = "")
    }
    // /api/me returns the member WRAPPED: {"user":{"id":…,"displayName":…}}. Parsing the top level
    // (the old bug) left id + displayName empty — so Home read "Connected" not "Performing as <name>",
    // and P205 auto-match never fired (empty userId ⇒ the "Who are you?" picker always appeared). A31.
    @Serializable private data class MeResp(val user: Me = Me())
    @Serializable private data class Me(val id: String = "", val displayName: String = "")

    /** A31: LIVE connection state for the Home landing — resolved from an actual round-trip, never the
     *  cached cookie. [Presence.Unreachable] on timeout/IO (server down → Home reads "Offline");
     *  [Presence.Unauthorized] when the server answers but the session is gone/expired (→ "Connect");
     *  [Presence.Online] carries the name/band for "Performing as …". Short [timeoutMs] so a dead
     *  server can't hang Home on the "Checking…" state. */
    suspend fun probePresence(timeoutMs: Long = 3000): Presence {
        val ck = cookie() ?: return Presence.Unauthorized
        return runCatching {
            withTimeout(timeoutMs) {
                val me = client.get("$baseUrl/api/me") { header("Cookie", ck) }
                when {
                    me.status.isSuccess() -> {
                        val body = me.body<MeResp>().user
                        // A38 multi-band ruling: carry a LABEL, not an arbitrary firstOrNull() — the
                        // count is free (we already fetch the whole list). bandLabel: ""/name/"N bands".
                        val names = client.get("$baseUrl/api/bands") { header("Cookie", ck) }
                            .body<Bands>().bands.map { it.name }.filter { it.isNotEmpty() }
                        Presence.Online(body.id, body.displayName, bandLabel(names))
                    }
                    me.status == HttpStatusCode.Unauthorized -> Presence.Unauthorized
                    else -> Presence.Unreachable // 5xx / unexpected — treat as not-usable
                }
            }
        }.getOrDefault(Presence.Unreachable) // timeout / connection refused / DNS
    }

    /** Log in against the persisted server URL, or [url]; on success store the session cookie. The app moves to [url]
     *  only then, so giving up on another server's sign-in signs nobody out. Returns a human-readable error message, or
     *  null on success. */
    suspend fun connect(username: String, password: String, url: String? = null): String? {
        val base = url?.serverBase() ?: baseUrl
        val resp = client.post("$base/api/auth/login") {
            contentType(ContentType.Application.Json)
            setBody(LoginReq(username, password))
        }
        if (!resp.status.isSuccess()) {
            return if (resp.status == HttpStatusCode.Unauthorized) "Wrong username or password"
            else "Couldn't sign in (${resp.status.value})"
        }
        val kept = if (url != null) moveWithSession(resp, base) else keepSession(resp, base)
        return if (kept) null else "The server didn't return a session"
    }

    /** Points the app at [base] and stores the session [resp] opened there. Without a session nothing changes. */
    private fun moveWithSession(resp: HttpResponse, base: String): Boolean {
        if (resp.headers.getAll("Set-Cookie").isNullOrEmpty()) return false
        switchServer(base)
        return keepSession(resp, base)
    }

    /** Stores the session [resp] opened on [url]; false when it carries none. */
    private fun keepSession(resp: HttpResponse, url: String): Boolean {
        val setCookie = resp.headers.getAll("Set-Cookie")?.firstOrNull() ?: return false
        storage.putSecret(SESSION_COOKIE_KEY, setCookie.substringBefore(';')) // name=value only
        storage.putSecret(SESSION_ORIGIN_KEY, originOf(url))                  // bind it to this server
        emailRequests.clear()
        return true
    }

    // T213 — log in by email. Every call names its server: the app stays on the one it uses, and signed in there, until
    // the login has succeeded. A link's token is a credential like an invite's: passed along, never stored or logged.
    private val emailRequests = EmailRequestMemory()

    @Serializable private data class AuthMethods(val password: Boolean = true, val email: Boolean = false)
    @Serializable private data class EmailLoginReq(val email: String, val next: String)
    @Serializable private data class EmailRegisterReq(val username: String, val displayName: String, val email: String, val next: String)
    @Serializable private data class EmailLoginResp(val requestId: String = "")
    @Serializable private data class EmailCodeReq(val requestId: String, val code: String)
    @Serializable private data class EmailLinkResp(val username: String = "")
    @Serializable private data class EmailSessionResp(val user: Who = Who(), val next: String = "") {
        @Serializable data class Who(val username: String = "")
    }
    @Serializable private class NoFields

    /** The ways of signing in to [url]. Passwords only for an older server (404) and when it does not answer. */
    suspend fun loginMethods(url: String): LoginMethods = quietly(LoginMethods()) {
        withTimeout(8_000) {
            val resp = client.get("${url.serverBase()}/api/auth/methods")
            if (resp.status.isSuccess()) resp.body<AuthMethods>().let { LoginMethods(it.password, it.email) } else LoginMethods()
        }
    }

    /** Asks [url] to email a link and a code to [email]. Null when it could not be asked. A request made less than a
     *  minute ago for the same address is returned as it is: see [EmailRequestMemory]. */
    suspend fun requestEmailLogin(url: String, email: String, next: String = ""): EmailRequest? {
        val base = url.serverBase()
        emailRequests.recent(base, email, System.currentTimeMillis())?.let { return it }
        return quietly(null) {
            val resp = client.post("$base/api/auth/email/request") {
                contentType(ContentType.Application.Json)
                setBody(EmailLoginReq(email, next))
            }
            if (!resp.status.isSuccess()) null
            else EmailRequest(base, email, resp.body<EmailLoginResp>().requestId, System.currentTimeMillis()).also(emailRequests::keep)
        }
    }

    /** T217 — asks [url] to email the code that creates [account]. A request made less than a minute ago for the same
     *  account and address is returned as it is, as in [requestEmailLogin]. */
    suspend fun requestEmailRegister(url: String, account: NewAccount, email: String, next: String = ""): EmailRegisterOutcome {
        val base = url.serverBase()
        val now = System.currentTimeMillis()
        emailRequests.recent(base, email, now)?.let {
            return if (it.newAccount == account) EmailRegisterOutcome.Asked(it) else EmailRegisterOutcome.TooSoon(it.secondsUntilResend(now))
        }
        return quietly(EmailRegisterOutcome.Failed(0)) {
            val resp = client.post("$base/api/auth/email/register") {
                contentType(ContentType.Application.Json)
                setBody(EmailRegisterReq(account.username, account.displayName, email, next))
            }
            if (!resp.status.isSuccess()) emailRegisterRefusal(resp.status.value)
            else EmailRegisterOutcome.Asked(
                EmailRequest(base, email, resp.body<EmailLoginResp>().requestId, System.currentTimeMillis(), account).also(emailRequests::keep),
            )
        }
    }

    suspend fun loginWithEmailCode(request: EmailRequest, code: String): EmailLoginOutcome =
        emailLogin(request.server, "verify", EmailCodeReq(request.requestId, code))

    suspend fun previewEmailLink(url: String, token: String): EmailLinkPreview = quietly(EmailLinkPreview.Failed(0)) {
        val resp = client.get("${url.serverBase()}/api/auth/email/link/$token")
        emailLinkPreview(resp.status.value, if (resp.status.isSuccess()) resp.body<EmailLinkResp>().username else null)
    }

    suspend fun loginWithEmailLink(url: String, token: String): EmailLoginOutcome = emailLogin(url.serverBase(), "link/$token", NoFields())

    /** On success the app moves to [base] and keeps the session, as after a password. */
    private suspend inline fun <reified T : Any> emailLogin(base: String, path: String, body: T): EmailLoginOutcome =
        quietly(EmailLoginOutcome.Failed(0)) {
            val resp = client.post("$base/api/auth/email/$path") {
                contentType(ContentType.Application.Json) // the server refuses anything else here
                setBody(body)
            }
            val session = if (resp.status.isSuccess()) resp.body<EmailSessionResp>() else null
            val outcome = emailLoginOutcome(resp.status.value, session?.user?.username, session?.next)
            if (outcome is EmailLoginOutcome.SignedIn) {
                if (!moveWithSession(resp, base)) return@quietly EmailLoginOutcome.Failed(resp.status.value)
                storage.putSecret(LAST_USERNAME_KEY, outcome.username)
            }
            outcome
        }

    private fun String.serverBase() = trim().trimEnd('/')

    /** [block], or [fallback] when the network or the answer fails. A cancelled call stays cancelled. */
    private inline fun <R> quietly(fallback: R, block: () -> R): R = try {
        block()
    } catch (e: kotlinx.coroutines.TimeoutCancellationException) {
        fallback
    } catch (e: kotlinx.coroutines.CancellationException) {
        throw e
    } catch (e: Exception) {
        fallback
    }

    // A52 — join-from-a-link. Both routes are `a.auth(...)`-wrapped, so a session for THIS server is
    // required; the flow arranges baseUrl == the link's origin (a Redeem is already there; signing in on the
    // link's server moves the app there) before calling either. The token is a bearer
    // credential passed as an argument — NEVER stored, NEVER logged (no logging plugin is installed, and
    // we log the host not the token anywhere else).
    @Serializable private data class InviteResp(
        val band: BandRef = BandRef(), val role: String = "", val valid: Boolean = false,
        val reason: String = "", val error: String = "",
    ) { @Serializable data class BandRef(val id: String = "", val name: String = "") }

    @Serializable private data class RegisterReq(val username: String, val displayName: String, val password: String)

    /** A57: create an account on [url] (`POST /api/auth/register`) so an invited newcomer can join. The route is
     *  unauthenticated and open already, so this widens NO capability — it makes the supported path
     *  reachable from the app. On [RegisterOutcome.Created] the caller signs in and continues the join;
     *  409 ⇒ [RegisterOutcome.NameTaken] (recoverable). Never sends/needs a session. */
    suspend fun register(url: String, username: String, displayName: String, password: String): RegisterOutcome =
        runCatching {
            val resp = client.post("${url.serverBase()}/api/auth/register") {
                contentType(ContentType.Application.Json)
                setBody(RegisterReq(username.trim(), displayName.trim(), password))
            }
            registerOutcome(resp.status.value)
        }.getOrElse { RegisterOutcome.Failed(0) }

    /** Preview `GET /api/invite-links/{token}` before committing → band + role, or the server's reason for
     *  an unusable link. No local cookie ⇒ [PreviewResult.NeedsSignIn] without a round-trip; a network
     *  failure ⇒ [PreviewResult.Failed] with status 0 (the sheet says "couldn't reach the server"). */
    suspend fun previewInvite(token: String): PreviewResult {
        val ck = cookie() ?: return PreviewResult.NeedsSignIn
        return runCatching {
            val resp = client.get("$baseUrl/api/invite-links/$token") { header("Cookie", ck) }
            val body = if (resp.status == HttpStatusCode.OK) resp.body<InviteResp>() else null
            previewOutcome(resp.status.value, body?.band?.name, body?.role, body?.valid ?: false, body?.reason)
        }.getOrElse { PreviewResult.Failed(0) }
    }

    /** Accept `POST /api/invite-links/{token}/accept` → membership. 410 Gone carries the server's reason
     *  (expired/revoked/exhausted); a network failure ⇒ [AcceptOutcome.Failed] with status 0. */
    suspend fun acceptInvite(token: String): AcceptOutcome {
        val ck = cookie() ?: return AcceptOutcome.NeedsSignIn
        return runCatching {
            val resp = client.post("$baseUrl/api/invite-links/$token/accept") { header("Cookie", ck) }
            val band = if (resp.status.isSuccess()) runCatching { resp.body<InviteResp>().band.name }.getOrNull() else null
            val reason = if (resp.status == HttpStatusCode.Gone) runCatching { resp.body<InviteResp>().error }.getOrNull() else null
            acceptOutcome(resp.status.value, band, reason)
        }.getOrElse { AcceptOutcome.Failed(0) }
    }

    @Serializable private data class VersionResp(val product: String = "", val apiVersion: Int = 0, val version: String = "")

    /** A52/T123: probe [url]'s `GET /api/version` (UNAUTHENTICATED, so it runs BEFORE any password field)
     *  and classify the host. The ConfirmServer path refuses to show a password unless this is
     *  [ServerIdentity.TroubaStack] — the real protection behind A53's scanner. A non-200/network failure
     *  ⇒ [ServerIdentity.Unreachable] (refuse, don't guess). Short timeout so a dead host can't hang the sheet. */
    suspend fun probeServerIdentity(url: String): ServerIdentity {
        val base = url.trim().trimEnd('/')
        return runCatching {
            withTimeout(8_000) {
                val resp = client.get("$base/api/version")
                val body = if (resp.status.isSuccess()) runCatching { resp.body<VersionResp>() }.getOrNull() else null
                serverIdentity(resp.status.value, body?.product, body?.apiVersion?.takeIf { it > 0 })
            }
        }.getOrElse { ServerIdentity.Unreachable }
    }

    /** A84 ⟨D2⟩: the `version` a joined server reports on `GET /api/version` (unauthenticated), for the About
     *  section. Null when it does not answer as a TroubaStack server — offline, unreachable, or foreign — which the
     *  screen shows as *unreachable*, never as an error. Same short timeout as the identity probe. */
    suspend fun serverVersion(url: String): String? {
        val base = url.trim().trimEnd('/')
        return runCatching {
            withTimeout(8_000) {
                val resp = client.get("$base/api/version")
                if (!resp.status.isSuccess()) return@withTimeout null
                resp.body<VersionResp>().takeIf { it.product == "troubastack" }?.version?.trim()?.ifEmpty { "unknown" }
            }
        }.getOrNull()
    }

    /** A52: point the app at [url], dropping any session bound to the OLD origin (defense-in-depth with
     *  [sessionCookieFor]). Only once signed in there: see [moveWithSession]. */
    private fun switchServer(url: String) {
        dropSessionIfOriginChanged(storage, url.trim(), clearWebCookies)
        storage.putSecret(CORE_URL_KEY, url.trim())
    }

    /** The origin the app currently points at (for A51's `joinDecision`). */
    val currentOrigin: String get() = server ?: ""

    /** Clear the persisted session (Storage is overwrite-only, so empty == signed out) — and drop the
     *  Studio web view's cookies too ([clearWebCookies]), so signing out signs out everywhere. */
    fun signOut() {
        val oldOrigin = storage.getSecret(SESSION_ORIGIN_KEY)                               // S2.3: capture BEFORE clearing
        val cookieName = storage.getSecret(SESSION_COOKIE_KEY)?.substringBefore('=')?.takeIf { it.isNotEmpty() }
        clearSession(storage::putSecret) // the tested storage half — keeps CORE_URL_KEY, touches no files
        clearWebCookies(oldOrigin, cookieName)
    }

    private fun cookie(): String? = server?.let { sessionCookieFor(storage::getSecret, it) }

    /** A92/T201 — the listing's fields that are not in the generated proto mirror: "edited since its last bake" (admins
     *  only; null = unknown), what changed, and the concert date. Read from the SAME response as [fetchManifest]; keyed
     *  by concert id. The mirror (BundleModel.kt) is generated from proto and must not be hand-edited. */
    @Serializable data class ConcertExtras(
        val concertId: String = "",
        val editedSinceBake: Boolean? = null,
        val changes: com.troubastack.shared.distribution.ConcertEdits? = null,
        val eventDate: String = "",
    )
    @Serializable private data class ConcertExtrasList(val concerts: List<ConcertExtras> = emptyList())
    private val extrasJson = kotlinx.serialization.json.Json { ignoreUnknownKeys = true }
    /** A92 — the extras from the last [fetchManifest], by concert id. */
    @Volatile var lastExtras: Map<String, ConcertExtras> = emptyMap()
        private set

    override suspend fun fetchManifest(): AvailableConcerts {
        val ck = cookie() ?: return AvailableConcerts()
        val bands = client.get("$baseUrl/api/bands") { header("Cookie", ck) }.body<Bands>()
        val all = ArrayList<AvailableConcert>()
        val extras = HashMap<String, ConcertExtras>()
        for (b in bands.bands) {
            val resp = client.get("$baseUrl/api/bands/${b.id}/concerts") { header("Cookie", ck) }
            if (!resp.status.isSuccess()) continue
            val text = resp.body<String>()
            extrasJson.decodeFromString(AvailableConcerts.serializer(), text).concerts.forEach {
                concertBand[it.concertId] = b.id
                all += it
            }
            runCatching { extrasJson.decodeFromString(ConcertExtrasList.serializer(), text) }.getOrNull()
                ?.concerts?.forEach { extras[it.concertId] = it }
        }
        lastExtras = extras
        return AvailableConcerts(all)
    }

    override suspend fun downloadBundle(
        concertId: String,
        destPath: String,
        onBytes: (bytesRead: Long, contentLength: Long) -> Unit,
    ) {
        val ck = cookie() ?: throw IllegalStateException("not connected")
        val bandId = concertBand[concertId]
            ?: run { fetchManifest(); concertBand[concertId] }
            ?: throw IllegalStateException("unknown concert $concertId")
        // Stream to disk — never hold the whole .tstage in memory (large bundles).
        client.prepareGet("$baseUrl/api/bands/$bandId/concerts/$concertId/bundle") {
            header("Cookie", ck)
        }.execute { resp ->
            if (!resp.status.isSuccess()) throw IllegalStateException("download failed (${resp.status.value})")
            // A42 ①: Content-Length for a determinate bar; ≤0 (absent/unparseable/chunked) ⇒ the UI
            // stays indeterminate — never fabricate a fraction.
            val total = resp.headers["Content-Length"]?.toLongOrNull() ?: -1L
            val channel = resp.bodyAsChannel()
            var read = 0L
            onBytes(0L, total)
            File(destPath).outputStream().use { out ->
                val buf = ByteArray(64 * 1024)
                while (true) {
                    val n = channel.readAvailable(buf, 0, buf.size)
                    if (n < 0) break
                    if (n > 0) {
                        out.write(buf, 0, n)
                        read += n
                        onBytes(read, total)
                    }
                }
            }
        }
    }

    @Serializable private data class BandDetail(val myRole: String = "")

    /** The bandId that owns [concertId], populating the cache via [fetchManifest] once if needed. */
    private suspend fun bandIdFor(concertId: String): String? =
        concertBand[concertId] ?: run { runCatching { fetchManifest() }; concertBand[concertId] }

    /** A42②: does the signed-in user ADMIN the band that owns [concertId]? Gates the Home Re-bake
     *  affordance (the server also 403s a non-admin — this just hides a control that would only fail). */
    suspend fun isBandAdmin(concertId: String): Boolean {
        val ck = cookie() ?: return false
        val bandId = bandIdFor(concertId) ?: return false
        return runCatching {
            val resp = client.get("$baseUrl/api/bands/$bandId") { header("Cookie", ck) }
            resp.status.isSuccess() && resp.body<BandDetail>().myRole == "admin"
        }.getOrElse { false }
    }

    /** A42② / T103: KICK a re-bake of [concertId]'s setlist, sending [bakeId] so the caller can poll
     *  progress. The POST returns promptly (202 Accepted) — the bake runs on the SERVER's context, so a
     *  dropped client no longer cancels it. Returns null on a successful kick, else a human message. The
     *  OUTCOME is NOT here — the caller polls [bakeProgress] to a terminal state (the source of truth). */
    suspend fun reBake(concertId: String, bakeId: String): String? {
        val ck = cookie() ?: return "You're not connected"
        val bandId = bandIdFor(concertId) ?: return "Unknown concert"
        val resp = client.post("$baseUrl/api/bands/$bandId/setlists/$concertId/bake") {
            header("Cookie", ck)
            header("X-Trouba-Bake-Id", bakeId)
        }
        return when {
            resp.status.isSuccess() -> null // 202 Accepted — kicked
            resp.status == HttpStatusCode.Forbidden -> "Only a band admin can bake"
            else -> "Couldn't start the bake (${resp.status.value})"
        }
    }

    /** A42② / T99: poll a running bake's progress by [bakeId]; null on 404/expired/old-server/any failure
     *  so the caller degrades to a plain "Baking…" (T99 §4) — the bake still completes server-side. */
    suspend fun bakeProgress(concertId: String, bakeId: String): BakeProgress? {
        val ck = cookie() ?: return null
        val bandId = bandIdFor(concertId) ?: return null
        return runCatching {
            val resp = client.get("$baseUrl/api/bands/$bandId/setlists/$concertId/bakes/$bakeId/progress") {
                header("Cookie", ck)
            }
            if (resp.status.isSuccess()) resp.body<BakeProgress>() else null
        }.getOrNull()
    }

    /** The signed-in user's id, for the T170 §6 identity prompt (does this note's `takenAs` match me?).
     *  Null if not connected or the round-trip fails — the caller then skips the prompt rather than guess. */
    suspend fun myUserId(): String? {
        val ck = cookie() ?: return null
        return runCatching {
            val me = client.get("$baseUrl/api/me") { header("Cookie", ck) }
            if (me.status.isSuccess()) me.body<MeResp>().user.id.ifEmpty { null } else null
        }.getOrNull()
    }

    /** T170 §6 (A70 Part B) — send one rehearsal note's PNG to Studio, where it prints as a reference
     *  UNDERLAY beneath the annotation layers (never a bakeable object — T170 §1). The bytes travel neutral
     *  (as authored); the meta carries the page's identity so the server can attach it to the right raster.
     *
     *  [overwrite] is OFF for a first send so the server's 409 (T170 §3.2) can fire and the caller can ask
     *  "a note already exists for this page — overwrite?" — only an explicit Re-send passes it on. The result
     *  distinguishes that 409 ([Exists]) from a plain failure so the tab knows to prompt vs. report. */
    suspend fun sendRehearsalNote(
        concertId: String, n: com.troubastack.shared.stage.notes.NoteEntry, png: ByteArray, overwrite: Boolean,
    ): NoteSendResult {
        val ck = cookie() ?: return NoteSendResult.Failed("You're not connected")
        val bandId = bandIdFor(concertId) ?: return NoteSendResult.Failed("Unknown concert")
        val q = if (overwrite) "?overwrite=1" else ""
        return runCatching {
            val resp = client.put("$baseUrl/api/bands/$bandId/songs/${n.songId}/rehearsal-notes/${n.pageInSong}$q") {
                header("Cookie", ck)
                setBody(MultiPartFormDataContent(formData {
                    append("file", png, Headers.build {
                        append(HttpHeaders.ContentType, "image/png")
                        append(HttpHeaders.ContentDisposition, "filename=\"note.png\"")
                    })
                    append("rasterHash", n.rasterHash)
                    append("concertId", concertId)
                    append("concertRev", n.concertRev.toString())
                    append("takenAs", n.takenAs)
                    append("width", n.width.toString())
                    append("height", n.height.toString())
                }))
            }
            when {
                resp.status.isSuccess() -> NoteSendResult.Ok
                resp.status == HttpStatusCode.Conflict -> NoteSendResult.Exists
                resp.status == HttpStatusCode.Forbidden -> NoteSendResult.Failed("Only a band member can send")
                resp.status == HttpStatusCode.PayloadTooLarge -> NoteSendResult.Failed("That note is too large to send")
                else -> NoteSendResult.Failed("Couldn't send (${resp.status.value})")
            }
        }.getOrElse { NoteSendResult.Failed("Couldn't reach the server") }
    }

    /** A77 §5 — remove this tablet's Studio copy of a note (the armed mirror-delete). The server DELETE is
     *  owner-keyed + idempotent (a 404 is success — nothing there is the desired end state). Returns true iff
     *  the copy is gone (or was never there); false on a real failure, so the caller can report/keep armed. */
    suspend fun deleteRehearsalNote(concertId: String, n: com.troubastack.shared.stage.notes.NoteEntry): Boolean {
        val ck = cookie() ?: return false
        val bandId = bandIdFor(concertId) ?: return false
        return runCatching {
            val resp = client.delete("$baseUrl/api/bands/$bandId/songs/${n.songId}/rehearsal-notes/${n.pageInSong}") {
                header("Cookie", ck)
            }
            resp.status.isSuccess() || resp.status == HttpStatusCode.NotFound
        }.getOrDefault(false)
    }
}

/** T170 §6 — the outcome of a send. [Exists] is the server's 409 (a note is already in Studio for this
 *  page and overwrite was not asked) — the caller prompts to overwrite; [Failed] carries a human message. */
sealed interface NoteSendResult {
    data object Ok : NoteSendResult
    data object Exists : NoteSendResult
    data class Failed(val message: String) : NoteSendResult
}

/** T170 §6 / A75 — what a bulk "Send all" does with one note. Lifted out of the composable so the one
 *  decision that must never regress is a pure, tested function (Fable A75 review). [marksSent] is the
 *  load-bearing invariant: ONLY a real [SENT] writes `sentAt`. A [CONFLICT] (a 409 on a note that is NOT
 *  locally sent — Studio holds SOME note for this page, but maybe not this drawing) must leave no marker,
 *  or the note would slip into the collapsed "Sent" group as if delivered when it was not (⟨D1⟩ R2). */
enum class BulkOutcome { SKIPPED, SENT, CONFLICT, FAILED;
    fun marksSent() = this == SENT
}

/** The bulk-send decision for one note. [alreadySent] short-circuits to [BulkOutcome.SKIPPED] before any
 *  upload (an already-sent note is never re-sent); otherwise [result] (the server's answer) decides. */
fun bulkNoteOutcome(alreadySent: Boolean, result: NoteSendResult?): BulkOutcome = when {
    alreadySent -> BulkOutcome.SKIPPED
    result is NoteSendResult.Ok -> BulkOutcome.SENT
    result is NoteSendResult.Exists -> BulkOutcome.CONFLICT
    else -> BulkOutcome.FAILED
}
