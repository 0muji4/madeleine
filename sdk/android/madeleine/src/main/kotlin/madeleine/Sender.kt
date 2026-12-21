package madeleine

import com.google.protobuf.CodedOutputStream
import com.google.protobuf.InvalidProtocolBufferException
import com.google.protobuf.MessageLite
import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import kotlin.random.Random
import madeleine.v1.Collect.CollectRequest
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.Platform
import madeleine.v1.Collect.UserProperty

/** The response of the delivery server to a request. */
internal class HttpResponse(
    val status: Int,
    /** The Retry-After header in milliseconds, or 0 if the header is missing or not in seconds. */
    val retryAfterMillis: Long,
    val body: ByteArray,
)

/** Sends a request body to the delivery server. */
internal interface Transport {
    /** Calls [completion] with the response, or with null if no response returned. */
    fun post(body: ByteArray, completion: (HttpResponse?) -> Unit)
}

/**
 * Sends the events and the user properties in an [EventStore] to the delivery server, the oldest events first and one request at a time.
 *
 * Call its methods only on the thread of [executor].
 */
internal class Sender(
    private val executor: ScheduledExecutorService,
    private val store: EventStore,
    private val transport: Transport,
    private val visitorId: String,
    /** Returns the language tag of the language that the user prefers most. */
    private val language: () -> String,
    private val appVersion: String,
    private val now: () -> Long = System::currentTimeMillis,
) {
    /** Receives the [CollectResponse] of each request whose events the delivery server accepted. */
    var onResponse: (CollectResponse) -> Unit = {}

    private var sending = false
    private var failures = 0
    private var timer: ScheduledFuture<*>? = null
    private var lastSentAt = 0L
    private val whenDone = mutableListOf<() -> Unit>()

    /** Sends the stored events together with the events that occur within 1 second. */
    fun sendSoon() {
        if (timer == null) {
            schedule(BATCH_DELAY_MILLIS)
        }
    }

    /** Sends the stored events as soon as 0.5 seconds have passed since the previous request. */
    fun sendWithoutWaiting() {
        // Keep the retry interval, so that the SDK does not send a request for each event while the delivery server is down.
        if (failures > 0) {
            sendSoon()
            return
        }
        sendAfterInterval()
    }

    /** Sends all the stored events, and calls [done] when no events are left or a request fails. */
    fun sendAll(done: () -> Unit) {
        whenDone.add(done)
        send()
    }

    /**
     * Sends at once the stored user properties and the oldest stored events that fit in one request, unless a request is in flight.
     * It deletes without sending the events older than 72 hours and the events that exceed the body limit by themselves.
     */
    fun send() {
        timer?.cancel(false)
        timer = null
        // The delivery server divides the user ID periods by the order of occurrence, so send the next events after the response.
        if (sending) {
            return
        }

        val language = this.language()
        val properties = store.userProperties.toList()
        val requestBytes = FIXED_REQUEST_BYTES + stringFieldBytes(language) + stringFieldBytes(appVersion) +
            properties.sumOf { fieldBytes(it) }
        val oldest = now() - MAX_EVENT_AGE_MILLIS
        val dropped = mutableSetOf<String>()
        val batch = mutableListOf<Event>()
        var bodyBytes = 0
        for (event in store.events) {
            if (event.occurredAtMs < oldest) {
                dropped.add(event.eventId)
                continue
            }
            val bytes = fieldBytes(event)
            if (requestBytes + bytes > MAX_BODY_BYTES) {
                dropped.add(event.eventId)
                continue
            }
            if (requestBytes + bodyBytes + bytes > MAX_BODY_BYTES) {
                break
            }
            batch.add(event)
            bodyBytes += bytes
        }
        store.remove(dropped)
        if (batch.isEmpty() && properties.isEmpty()) {
            finish()
            return
        }
        post(batch, properties, language)
    }

    private fun post(batch: List<Event>, properties: List<UserProperty>, language: String) {
        val body = CollectRequest.newBuilder()
            .setSentAtMs(now())
            .addAllEvents(batch)
            .setVisitorId(visitorId)
            .setPlatform(Platform.PLATFORM_ANDROID)
            // The delivery server matches them with the languages and the app versions of popups.
            .setLanguage(language)
            .setAppVersion(appVersion)
            .addAllUserProperties(properties)
            .build()
            .toByteArray()
        sending = true
        lastSentAt = now()
        transport.post(body) { response -> executor.execute { received(response, batch, properties) } }
    }

    private fun received(response: HttpResponse?, batch: List<Event>, properties: List<UserProperty>) {
        sending = false
        // If no response returned, it is unknown whether the request reached the delivery server, so retry.
        if (response == null || isRetryable(response.status)) {
            retry(response?.retryAfterMillis ?: 0)
            finish()
            return
        }
        // Events that got a 2xx response were recorded. Events that got any other status would not be accepted on retry either.
        failures = 0
        store.remove(batch.map { it.eventId }.toSet())
        store.removeUserProperties(properties)
        if (store.events.isEmpty() && store.userProperties.isEmpty()) {
            finish()
        } else {
            sendAfterInterval()
        }
        if (response.status in 200..299) {
            val collected = try {
                CollectResponse.parseFrom(response.body)
            } catch (e: InvalidProtocolBufferException) {
                // A 2xx response was returned, so the events were recorded.
                return
            }
            onResponse(collected)
        }
    }

    /** Sends at once if 0.5 seconds have passed since the previous request, or when 0.5 seconds have passed otherwise. */
    private fun sendAfterInterval() {
        // Even if the clock goes back, wait no longer than 0.5 seconds.
        val wait = minOf(lastSentAt + MIN_SEND_INTERVAL_MILLIS - now(), MIN_SEND_INTERVAL_MILLIS)
        if (wait <= 0) {
            send()
            return
        }
        schedule(wait)
    }

    /** Retries the stored events at intervals that grow as failures continue. */
    private fun retry(retryAfterMillis: Long) {
        failures++
        // Make the interval a random time up to the cap (full jitter), so that the retries of the apps that failed while the delivery server was down do not concentrate at the same time.
        val cap = minOf(MAX_RETRY_DELAY_MILLIS, FIRST_RETRY_DELAY_MILLIS shl minOf(failures - 1, 16))
        schedule(maxOf(Random.nextLong(cap + 1), retryAfterMillis))
    }

    private fun schedule(delayMillis: Long) {
        timer?.cancel(false)
        timer = executor.schedule({ sendAfterInterval() }, delayMillis, TimeUnit.MILLISECONDS)
    }

    private fun finish() {
        val done = whenDone.toList()
        whenDone.clear()
        done.forEach { it() }
    }

    companion object {
        /** The time that an event waits to be sent together with the events that occur after it. */
        const val BATCH_DELAY_MILLIS = 1_000L

        /** The delivery server limits the number of requests per minute for each visitor ID, so space out the requests. */
        const val MIN_SEND_INTERVAL_MILLIS = 500L

        /** The SDK stops resending an event 72 hours after it occurred. */
        const val MAX_EVENT_AGE_MILLIS = 72 * 60 * 60 * 1_000L

        /** The delivery server rejects request bodies larger than 64 KiB. */
        const val MAX_BODY_BYTES = 64 * 1024

        /**
         * The bytes of sent_at_ms (a tag and at most 10 bytes of varint), visitor_id (a tag, a length and 26 characters)
         * and platform (a tag and a value).
         */
        const val FIXED_REQUEST_BYTES = 11 + 28 + 2
        const val FIRST_RETRY_DELAY_MILLIS = 1_000L
        const val MAX_RETRY_DELAY_MILLIS = 60_000L
    }
}

/** The number of bytes that adding one event or user property to a [CollectRequest] adds. */
private fun fieldBytes(message: MessageLite): Int {
    val length = message.serializedSize
    return 1 + CodedOutputStream.computeUInt32SizeNoTag(length) + length
}

/** The number of bytes of a string field of a [CollectRequest]. An empty string is not serialized. */
private fun stringFieldBytes(value: String): Int =
    if (value.isEmpty()) 0 else CodedOutputStream.computeStringSize(1, value)

/** Reports whether the status code means that the request was temporarily not accepted. */
private fun isRetryable(status: Int): Boolean = status == 408 || status == 429 || status >= 500
