// T213 — the pure half of logging in by email: what the server's answers mean, and which request an emailed code belongs
// to. The server says the same thing whether an address is known or not, so nothing here may claim that an email left.
package com.troubastack.shared.join

/** The server sends one email a minute to an address; asked sooner, it answers as usual and sends nothing. */
const val EMAIL_RESEND_MS: Long = 60_000

/** T216 — the ways of signing in a server takes. An older server does not say: passwords only. */
data class LoginMethods(val password: Boolean = true, val email: Boolean = false)

/** T217 — the account that typing the emailed code will create. */
data class NewAccount(val username: String, val displayName: String)

/** An email that was asked for. Its code works only together with [requestId], and creates [newAccount] first if set. */
data class EmailRequest(
    val server: String, val email: String, val requestId: String, val sentAtMs: Long, val newAccount: NewAccount? = null,
)

/**
 * Keeps the last request for as long as the app runs. Asked again for the same address within the minute, the server
 * sends no second email, so the code of the first one must be used with the first request.
 */
class EmailRequestMemory {
    private var last: EmailRequest? = null

    fun recent(server: String, email: String, nowMs: Long): EmailRequest? =
        last?.takeIf { it.server == server && it.email == email && nowMs - it.sentAtMs in 0 until EMAIL_RESEND_MS }

    fun keep(request: EmailRequest) { last = request }

    /** Once signed in, whichever way. */
    fun clear() { last = null }
}

/** `POST /api/auth/email/register` */
sealed interface EmailRegisterOutcome {
    data class Asked(val request: EmailRequest) : EmailRegisterOutcome

    /** 409 — the username is taken. */
    data object NameTaken : EmailRegisterOutcome

    /** The server would silently send nothing: the last email to this address, for another request, is too recent. */
    data class TooSoon(val seconds: Int) : EmailRegisterOutcome

    /** 429 — too many registrations on this server in the last hour. */
    data object Busy : EmailRegisterOutcome

    /** Anything else; 0 is a network failure. */
    data class Failed(val status: Int) : EmailRegisterOutcome
}

fun emailRegisterRefusal(status: Int): EmailRegisterOutcome = when (status) {
    409 -> EmailRegisterOutcome.NameTaken
    429 -> EmailRegisterOutcome.Busy
    else -> EmailRegisterOutcome.Failed(status)
}

/** Whole seconds until the server will send another email to this address. */
fun EmailRequest.secondsUntilResend(nowMs: Long): Int =
    ((sentAtMs + EMAIL_RESEND_MS - nowMs + 999) / 1000).coerceIn(0, EMAIL_RESEND_MS / 1000).toInt()

/** `GET /api/auth/email/link/{token}` — whose account the link opens. Looking does not use it up. */
sealed interface EmailLinkPreview {
    data class Ready(val username: String) : EmailLinkPreview

    /** 404 — expired, already used, or the server no longer offers email login. */
    data object Gone : EmailLinkPreview

    /** Anything else; 0 is a network failure. */
    data class Failed(val status: Int) : EmailLinkPreview
}

fun emailLinkPreview(status: Int, username: String?): EmailLinkPreview = when {
    status == 200 && !username.isNullOrBlank() -> EmailLinkPreview.Ready(username)
    status == 404 -> EmailLinkPreview.Gone
    else -> EmailLinkPreview.Failed(status)
}

/** An account name as the app's own sentences may carry it: it comes from a server that may not be trusted, so it can
 *  neither fill the screen nor break or reverse the line. */
fun shownUsername(name: String): String {
    val plain = name.filterNot { it.isISOControl() || it.category in UNSHOWN }
    return if (plain.length > 40) plain.take(40) + "…" else plain
}
private val UNSHOWN = setOf(CharCategory.FORMAT, CharCategory.LINE_SEPARATOR, CharCategory.PARAGRAPH_SEPARATOR)

/** The outcome of signing in with a link or a code. */
sealed interface EmailLoginOutcome {
    /** [next]: the path the login was asked from, or "". */
    data class SignedIn(val username: String, val next: String) : EmailLoginOutcome

    /** The link or code is wrong, used or expired (401 for a code, 404 for a link). */
    data object Refused : EmailLoginOutcome

    data class Failed(val status: Int) : EmailLoginOutcome
}

fun emailLoginOutcome(status: Int, username: String?, next: String?): EmailLoginOutcome = when {
    status == 200 && !username.isNullOrBlank() -> EmailLoginOutcome.SignedIn(username, next.orEmpty())
    status == 401 || status == 404 -> EmailLoginOutcome.Refused
    else -> EmailLoginOutcome.Failed(status)
}
