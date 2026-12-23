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
import com.troubastack.shared.join.EMAIL_RESEND_MS
import com.troubastack.shared.join.EmailLoginOutcome
import com.troubastack.shared.join.EmailRequest
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/** T213 — does [server] offer email login? False until it says so, so a server without it shows nothing new. A null
 *  [server] is not asked. */
@Composable
internal fun emailLoginOffered(server: String?, transport: HttpTransport): Boolean {
    var offeredBy by remember { mutableStateOf<String?>(null) }
    LaunchedEffect(server) { if (server != null && transport.emailLoginOffered(server)) offeredBy = server }
    return server != null && offeredBy == server
}

/**
 * T213 — sign in to [server] without a password: ask for the address, then for the code of the email (its link and QR
 * go through the join sheet). Used by Connect and by the join sheet's sign-in step. [next] is the in-app path to
 * return to, carried by the emailed link. [onScan] is null where there is no camera scanner: then only the code is offered.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun EmailSignIn(
    server: String,
    transport: HttpTransport,
    next: String = "",
    onScan: (() -> Unit)? = null,
    onPassword: () -> Unit,
    onSignedIn: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    var email by remember { mutableStateOf("") }
    var code by remember { mutableStateOf("") }
    var sent by remember { mutableStateOf<EmailRequest?>(null) }
    var busy by remember { mutableStateOf(false) }
    var error by remember { mutableStateOf<String?>(null) }

    fun ask(to: String) {
        busy = true; error = null
        scope.launch {
            val r = transport.requestEmailLogin(server, to, next)
            busy = false
            if (r == null) error = "Couldn't ask for the email. Check the address and your connection." else { sent = r; code = "" }
        }
    }

    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(12.dp)) {
        val request = sent
        if (request == null) {
            val canSend = !busy && email.isNotBlank()
            val send = { ask(email.trim()) }
            OutlinedTextField(
                email, { email = it }, label = { Text("Email") }, singleLine = true, enabled = !busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Email),
                modifier = Modifier.fillMaxWidth().submitOnEnter(canSend, send),
            )
            Text("It works with an address you have confirmed in your profile.", style = MaterialTheme.typography.bodySmall)
            error?.let { ErrorLine(it) }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(onClick = onPassword, enabled = !busy) { Text("Use my password") }
                Button(enabled = canSend, onClick = send) { Text(if (busy) "Sending…" else "Email me a login link") }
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
                        is EmailLoginOutcome.Failed -> error = if (r.status == 0) "Couldn't reach the server." else "Couldn't sign in (${r.status})."
                    }
                }
                Unit
            }
            Text(
                "If ${request.email} is confirmed on an account, an email is on its way. " +
                    (if (onScan != null) "Type its code here, or scan its QR code. " else "Type its code here. ") +
                    "Check the spam folder too.",
                style = MaterialTheme.typography.bodyMedium,
            )
            OutlinedTextField(
                code, { code = it }, label = { Text("Code from the email") }, singleLine = true, enabled = !busy,
                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                modifier = Modifier.fillMaxWidth().submitOnEnter(canSignIn, signIn),
            )
            error?.let { ErrorLine(it) }
            val wait = secondsUntilResend(request)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                TextButton(onClick = { sent = null; error = null }, enabled = !busy) { Text("Use another address") }
                TextButton(onClick = { ask(request.email) }, enabled = !busy && wait == 0) { Text(if (wait > 0) "Send again in $wait s" else "Send again") }
                if (onScan != null) TextButton(onClick = onScan, enabled = !busy) { Text("Scan the QR code") }
                Button(enabled = canSignIn, onClick = signIn) { Text(if (busy) "Signing in…" else "Sign in") }
            }
            TextButton(onClick = onPassword, enabled = !busy) { Text("Use my password") }
        }
    }
}

@Composable
private fun ErrorLine(text: String) = Text(text, style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.error)

/** Counts down to the moment the server will send another email to this address. */
@Composable
private fun secondsUntilResend(request: EmailRequest): Int {
    fun left() = ((request.sentAtMs + EMAIL_RESEND_MS - System.currentTimeMillis() + 999) / 1000).coerceIn(0, EMAIL_RESEND_MS / 1000).toInt()
    var seconds by remember(request) { mutableStateOf(left()) }
    LaunchedEffect(request) {
        while (left() > 0) { delay(500); seconds = left() }
    }
    return seconds
}
