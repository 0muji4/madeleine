package madeleine

import java.io.File
import java.util.concurrent.Executors
import madeleine.v1.Collect.CollectRequest
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.Platform
import madeleine.v1.Collect.UserProperty
import madeleine.v1.Collect.Value
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Records the requests, and returns the responses that the test gives, in order. */
internal class FakeTransport : Transport {
    val requests = mutableListOf<CollectRequest>()
    private val completions = mutableListOf<(HttpResponse?) -> Unit>()

    override fun post(body: ByteArray, completion: (HttpResponse?) -> Unit) {
        requests.add(CollectRequest.parseFrom(body))
        completions.add(completion)
    }

    /** Returns [response] to the oldest request without a response. */
    fun respond(response: HttpResponse?) {
        completions.removeAt(0)(response)
    }
}

class SenderTest {
    @get:Rule val folder = TemporaryFolder()

    private val visitorId = "QH4X7KD2MZB6JW3RNT5YPVLC2E"
    private val sentAt = 1_797_160_920_000L

    @Test
    fun sendsTheOldestEventsFirstOneRequestAtATime() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(folder.newFolder(), "events"))
        val transport = FakeTransport()
        var now = sentAt
        val sender = Sender(executor, store, transport, visitorId, { "" }, "") { now }
        val screenView = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setOccurredAtMs(1_797_160_915_000)
            .build()
        val addToCart = Event.newBuilder()
            .setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d")
            .setName("add_to_cart")
            .setOccurredAtMs(1_797_160_918_000)
            .build()
        val purchase = Event.newBuilder()
            .setEventId("9f4a1c6e-8d2b-4a7f-b3e5-6c1d9a2f8e7b")
            .setName("purchase")
            .setOccurredAtMs(1_797_160_920_000)
            .build()
        val want = listOf(listOf(screenView, addToCart), listOf(purchase))
        store.append(screenView)
        store.append(addToCart)

        executor.submit(
            Runnable {
                sender.send()
                store.append(purchase)
                sender.send()
            },
        ).get()
        now += 1_000
        transport.respond(HttpResponse(200, 0, ByteArray(0)))
        executor.submit(Runnable {}).get()

        assertEquals(want, transport.requests.map { it.eventsList })
    }

    @Test
    fun deletesTheEventsUnlessTheDeliveryServerTemporarilyRejectsThem() {
        val screenView = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setOccurredAtMs(1_797_160_915_000)
            .build()
        data class Case(val name: String, val response: HttpResponse?, val want: List<Event>)
        val tests = listOf(
            Case("200", HttpResponse(200, 0, ByteArray(0)), emptyList()),
            Case("400", HttpResponse(400, 0, ByteArray(0)), emptyList()),
            Case("408", HttpResponse(408, 0, ByteArray(0)), listOf(screenView)),
            Case("429", HttpResponse(429, 30_000, ByteArray(0)), listOf(screenView)),
            Case("503", HttpResponse(503, 0, ByteArray(0)), listOf(screenView)),
            Case("no response", null, listOf(screenView)),
        )
        for (tt in tests) {
            val executor = Executors.newSingleThreadScheduledExecutor()
            val store = EventStore(File(folder.newFolder(), "events"))
            val transport = FakeTransport()
            val sender = Sender(executor, store, transport, visitorId, { "" }, "") { sentAt }
            store.append(screenView)

            executor.submit(Runnable { sender.send() }).get()
            transport.respond(tt.response)
            executor.submit(Runnable {}).get()

            assertEquals("after a response of ${tt.name}", tt.want, store.events)
        }
    }

    @Test
    fun dropsTheEventsOlderThan72Hours() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(folder.newFolder(), "events"))
        val transport = FakeTransport()
        val sender = Sender(executor, store, transport, visitorId, { "" }, "") { sentAt }
        val tooOld = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setOccurredAtMs(sentAt - 72 * 60 * 60 * 1_000 - 1)
            .build()
        val oldest = Event.newBuilder()
            .setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d")
            .setName("add_to_cart")
            .setOccurredAtMs(sentAt - 72 * 60 * 60 * 1_000)
            .build()
        store.append(tooOld)
        store.append(oldest)

        executor.submit(Runnable { sender.send() }).get()

        assertEquals(listOf(listOf(oldest)), transport.requests.map { it.eventsList })
        assertEquals(listOf(oldest), store.events)
    }

    @Test
    fun splitsTheEventsAtTheBodyLimit() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(folder.newFolder(), "events"))
        val transport = FakeTransport()
        var now = sentAt
        val sender = Sender(executor, store, transport, visitorId, { "" }, "") { now }
        val tooLarge = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("search")
            .putParams("query", Value.newBuilder().setStringValue("a".repeat(70_000)).build())
            .setOccurredAtMs(1_797_160_910_000)
            .build()
        val large = (1..3).map { i ->
            Event.newBuilder()
                .setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3$i")
                .setName("search")
                .putParams("query", Value.newBuilder().setStringValue("a".repeat(30_000)).build())
                .setOccurredAtMs(1_797_160_915_000L + i)
                .build()
        }
        val want = listOf(listOf(large[0], large[1]), listOf(large[2]))
        store.append(tooLarge)
        large.forEach(store::append)

        executor.submit(Runnable { sender.send() }).get()
        now += 1_000
        transport.respond(HttpResponse(200, 0, ByteArray(0)))
        executor.submit(Runnable {}).get()

        assertEquals(want, transport.requests.map { it.eventsList })
    }

    @Test
    fun sendsTheUserPropertiesUntilTheDeliveryServerAcceptsThem() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(folder.newFolder(), "events"))
        val transport = FakeTransport()
        val sender = Sender(executor, store, transport, visitorId, { "" }, "") { sentAt }
        val plan = UserProperty.newBuilder().setName("plan").setStringValue("free").setSetAtMs(1_797_160_915_000).build()
        store.setUserProperty(plan)

        executor.submit(Runnable { sender.send() }).get()
        transport.respond(HttpResponse(503, 0, ByteArray(0)))
        executor.submit(Runnable {}).get()
        val kept = store.userProperties.toList()
        executor.submit(Runnable { sender.send() }).get()
        transport.respond(HttpResponse(200, 0, ByteArray(0)))
        executor.submit(Runnable {}).get()

        assertEquals(listOf(listOf(plan), listOf(plan)), transport.requests.map { it.userPropertiesList })
        assertEquals(listOf(emptyList<Event>(), emptyList<Event>()), transport.requests.map { it.eventsList })
        assertEquals(listOf(plan), kept)
        assertEquals(emptyList<UserProperty>(), store.userProperties)
    }

    @Test
    fun sendsTheFieldsOtherThanTheEvents() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(folder.newFolder(), "events"))
        val transport = FakeTransport()
        val sender = Sender(executor, store, transport, visitorId, { "ja-JP" }, "3.2.1") { sentAt }
        val screenView = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setOccurredAtMs(1_797_160_915_000)
            .build()
        val want = CollectRequest.newBuilder()
            .setSentAtMs(1_797_160_920_000)
            .addEvents(screenView)
            .setVisitorId("QH4X7KD2MZB6JW3RNT5YPVLC2E")
            .setPlatform(Platform.PLATFORM_ANDROID)
            .setLanguage("ja-JP")
            .setAppVersion("3.2.1")
            .build()
        store.append(screenView)

        executor.submit(Runnable { sender.send() }).get()

        assertEquals(listOf(want), transport.requests)
    }
}
