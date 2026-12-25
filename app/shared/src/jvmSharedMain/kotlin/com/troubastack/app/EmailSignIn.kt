package com.troubastack.app

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Button
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import com.troubastack.shared.join.EmailLoginOutcome
import com.troubastack.shared.join.EmailRegisterOutcome
import com.troubastack.shared.join.EmailRequest
import com.troubastack.shared.join.LoginMethods
import com.troubastack.shared.join.NewAccount
import com.troubastack.shared.join.secondsUntilResend
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** T213 — the ways of signing in to [server]. Passwords only until it answers, so a server without email login shows
 *  nothing new. A null [server] is not asked. A new [refusals] count asks again: the first answer may have been lost, and
 *  the password form does not work on a server without passwords. */
@Composable
internal fun loginMethods(server: String?, transport: HttpTransport, refusals: Int): LoginMethods {
    var answer by remember { mutableStateOf<Pair<String, LoginMethods>?>(null) }
    LaunchedEffect(server, refusals) { if (server != null) transport.loginMethods(server)?.let { answer = server to it } }
    return answer?.takeIf { it.first == server }?.second ?: LoginMethods()
}

/** T217 — a server that takes no password and cannot send emails. */
@Composable
internal fun NoSignIn() = Text(
    "This server can't send emails right now, so nobody can sign in. Ask the person who runs it for a login link, " +
        "then paste it in the Invite tab of \"Connect to your band\".",
    style = MaterialTheme.typography.bodyMedium,
)

/**
 * T213 — sign in to [server] without a password: ask for the address, then for the code of the email (its link and QR
 * go through the join sheet). Used by Connect and by the join sheet's sign-in step. [next] is the in-app path to
 * return to, carried by the emailed link. [onScan] is null where there is no camera scanner: then only the code is offered.
 * [onPassword] is null on a server that takes no password. With [newAccount] it asks for a username too, and the code
 * creates the account (T217).
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun EmailSignIn(
    server: String,
    transport: HttpTransport,
    next: String = "",
    onScan: (() -> Unit)? = null,
    newAccount: Boolean = false,
    onPassword: (() -> Unit)?,
    onSignedIn: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var username by remember { mutableStateOf("") }
    var displayName by remember { mutableStateOf("") }
    var email by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var sent by remember { mutableStateOf<EmailRequest?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    fun ask(to: String, account: NewAccount?) {
        busy = true; error = null
        scope.launch {
            val r = if (account != null) transport.requestEmailRegister(server, account, to, next)
                else transport.requestEmailLogin(server, to, next)?.let(EmailRegisterOutcome::Asked)
            busy = false
            when (r) {
                is EmailRegisterOutcome.Asked -> { sent = r.request; code = "" }
                EmailRegisterOutcome.NameTaken -> error = "That name is taken — try another."
                is EmailRegisterOutcome.TooSoon -> error = "Wait ${r.seconds} s before asking for another email."
                EmailRegisterOutcome.Busy -> error = "Too many accounts were asked for on this server. Try again in an hour."
                is EmailRegisterOutcome.Failed, null -> error = "Couldn't ask for the email. Check the address and your connection."
            }
        }
    }

    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        val request = sent
        if (request == null) {
            val canSend = !busy && email.isNotBlank() && (!newAccount || username.isNotBlank() && displayName.isNotBlank())
            val send = { ask(email.trim(), if (newAccount) NewAccount(username.trim(), displayName.trim()) else null) }
            if (newAccount) {
                OutlinedTextField(username, { username = it }, label = { Text("Username") }, singleLine = true, enabled = !busy, modifier = Modifier.fillMaxWidth().submitOnEnter(canSend, send))
                OutlinedTextField(displayName, { displayName = it }, label = { Text("Display name") }, singleLine = true, enabled = !busy, modifier = Modifier.fillMaxWidth().submitOnEnter(canSend, send))
            }
            OutlinedTextField(
                email, { email = it }, label = { Text("Email") }, singleLine = true, enabled = !busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
                modifier = Modifier.fillMaxWidth().submitOnEnter(canSend, send),
            )
            Text(
                if (newAccount) "A code sent to this address creates the account." else "It works with an address you have confirmed in your profile.",
                style = MaterialTheme.typography.bodySmall,
            )
            if (onPassword == null && !newAccount) NoAddressHelp()
            error?.let { ErrorLine(it) }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                if (onPassword != null) TextButton(onClick = onPassword, enabled = !busy) { Text("Use my password") }
                Button(enabled = canSend, onClick = send) { Text(if (busy) "Sending…" else if (newAccount) "Email me a code" else "Email me a login link") }
            }
        } else {
            val canSignIn = !busy && code.isNotBlank()
            val signIn = {
                busy = true; error = null
                scope.launch {
                    val r = transport.loginWithEmailCode(request, code)
                    busy = false
                    when (r) {
                        is EmailLoginOutcome.SignedIn -> onSignedIn()
                        EmailLoginOutcome.Refused -> error = "This code is wrong or no longer valid. If it keeps failing, ask for a new email."
                        is EmailLoginOutcome.Failed -> error = when {
                            r.status == 0 -> "Couldn't reach the server."
                            r.status == 409 && request.newAccount != null -> "That name or address was taken in the meantime. Go back and try another."
                            else -> "Couldn't sign in (${r.status})."
                        }
                    }
                }
                Unit
            }
            val account = request.newAccount
            Text(
                if (account != null) "An email is on its way to ${request.email}. Type its code here to create the account @${account.username}. Check the spam folder too."
                else "If ${request.email} is confirmed on an account, an email is on its way. " +
                    (if (onScan != null) "Type its code here, or scan its QR code. " else "Type its code here. ") +
                    "Check the spam folder too.",
                style = MaterialTheme.typography.bodyMedium,
            )
            if (onPassword == null && account == null) NoAddressHelp()
            OutlinedTextField(
                code, { code = it }, label = { Text("Code from the email") }, singleLine = true, enabled = !busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth().submitOnEnter(canSignIn, signIn),
            )
            error?.let { ErrorLine(it) }
            // Right under the field: after the other buttons it was cut off on a phone.
            Button(enabled = canSignIn, onClick = signIn) { Text(if (busy) "Signing in…" else if (account != null) "Create account" else "Sign in") }
            val wait = secondsUntilResend(request)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(onClick = { sent = null; error = null }, enabled = !busy) { Text(if (account != null) "Back" else "Use another address") }
                TextButton(onClick = { ask(request.email, account) }, enabled = !busy && wait == 0) { Text(if (wait > 0) "Send again in $wait s" else "Send again") }
                if (onScan != null && account == null) TextButton(onClick = onScan, enabled = !busy) { Text("Scan the QR code") }
            }
            if (onPassword != null) TextButton(onClick = onPassword, enabled = !busy) { Text("Use my password") }
        }
    }
}

/** On a server without passwords. Shown to everyone: only where it applies, it would tell whether an address has an account. */
@Composable
private fun NoAddressHelp() = Text(
    "If you never confirmed one, ask the person who runs this server for a login link.",
    style = MaterialTheme.typography.bodySmall,
)

@Composable
private fun ErrorLine(text: String) = Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)

/** Counts down to the moment the server will send another email to this address. */
@Composable
private fun secondsUntilResend(request: EmailRequest): Int {
    fun left() = request.secondsUntilResend(System.currentTimeMillis())
    var seconds by remember(request) { mutableStateOf(left()) }
    LaunchedEffect(request) {
        while (left() > 0) { delay(500); seconds = left() }
    }
    return seconds
}
