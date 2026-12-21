package madeleine

import java.io.File
import java.util.concurrent.Executors
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.Popup
import madeleine.v1.Collect.PopupDecision
import madeleine.v1.Collect.UserProperty
import madeleine.v1.Collect.Value
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class ClientTest {
    @get:Rule val folder = TemporaryFolder()

    private val launchedAt = 1_797_160_920_000L

    @Test
    fun attachesTheUserIdToTheEventsBeforeStart() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val directory = folder.newFolder()
        val store = EventStore(File(directory, "events"))
        // Give the clock of the launch, so that the sender does not drop the events as older than 72 hours.
        val sender = Sender(executor, store, FakeTransport(), "QH4X7KD2MZB6JW3RNT5YPVLC2E", { "" }, "") { launchedAt }
        val popups = PopupScheduler(executor, load = { _, loaded -> loaded(null) }) { _, _, _ -> }
        val client = Client(store, sender, popups, File(directory, "condition_event_names"))
        val want = listOf(listOf("screen_view", "u-1001"), listOf("add_to_cart", "u-1001"))

        var storedBeforeStart = listOf<Event>()
        executor.submit(
            Runnable {
                client.recordScreenView("HomeActivity", launchedAt)
                client.record("add_to_cart", emptyMap(), launchedAt + 1_000)
                storedBeforeStart = store.events.toList()
                client.start("u-1001")
            },
        ).get()

        assertEquals(emptyList<Event>(), storedBeforeStart)
        assertEquals(want, store.events.map { listOf(it.name, it.userId) })
    }

    @Test
    fun attachesTheScreenNameOfTheLastScreenView() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val directory = folder.newFolder()
        val store = EventStore(File(directory, "events"))
        val sender = Sender(executor, store, FakeTransport(), "QH4X7KD2MZB6JW3RNT5YPVLC2E", { "" }, "") { launchedAt }
        val popups = PopupScheduler(executor, load = { _, loaded -> loaded(null) }) { _, _, _ -> }
        val client = Client(store, sender, popups, File(directory, "condition_event_names"))
        val want = listOf(
            listOf("screen_view", "HomeActivity"),
            listOf("screen_view", "ItemActivity"),
            listOf("add_to_cart", "ItemActivity"),
        )

        executor.submit(
            Runnable {
                client.start("")
                client.recordScreenView("HomeActivity", launchedAt)
                client.recordScreenView("ItemActivity", launchedAt + 3_000)
                client.record("add_to_cart", emptyMap(), launchedAt + 5_000)
            },
        ).get()

        assertEquals(want, store.events.map { listOf(it.name, it.screenName) })
    }

    @Test
    fun recordsPopupInteractionsAsEvents() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val directory = folder.newFolder()
        val store = EventStore(File(directory, "events"))
        val transport = FakeTransport()
        val sender = Sender(executor, store, transport, "QH4X7KD2MZB6JW3RNT5YPVLC2E", { "" }, "") { launchedAt }
        var trackShown: ((String) -> Unit)? = null
        val popups = PopupScheduler(executor, { launchedAt }, { _, loaded -> loaded(null) }) { _, _, track ->
            trackShown = track
        }
        val client = Client(store, sender, popups, File(directory, "condition_event_names"))
        val want = listOf(listOf("popup_impression", "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"))

        executor.submit(
            Runnable {
                client.start("")
                client.recordScreenView("ItemActivity", launchedAt)
            },
        ).get()
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder()
                    .setEventId(transport.requests[0].getEvents(0).eventId)
                    .setPopup(
                        Popup.newBuilder()
                            .setPopupId("0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21")
                            .setHeadline("Year-end sale now on")
                            .setButtonLabel("Shop the sale")
                            .setButtonUrl("/sale"),
                    ),
            )
            .build()
        transport.respond(HttpResponse(200, 0, response.toByteArray()))
        executor.submit(Runnable {}).get()
        trackShown?.invoke("popup_impression")
        executor.submit(Runnable {}).get()

        assertEquals(want, store.events.map { listOf(it.name, it.paramsMap["popup_id"]?.stringValue.orEmpty()) })
    }

    @Test
    fun convertsParameterValues() {
        val params = mapOf<String, Any>(
            "item_id" to "A-1001",
            "quantity" to 2,
            "price" to 2980L,
            "discount" to 0.1,
            "gift" to true,
            "tags" to listOf("sale"),
        )
        val want = mapOf(
            "item_id" to Value.newBuilder().setStringValue("A-1001").build(),
            "quantity" to Value.newBuilder().setIntValue(2).build(),
            "price" to Value.newBuilder().setIntValue(2980).build(),
            "discount" to Value.newBuilder().setDoubleValue(0.1).build(),
            "gift" to Value.newBuilder().setBoolValue(true).build(),
            "tags" to null,
        )

        val got = params.mapValues { (_, value) -> toValue(value) }

        assertEquals(want, got)
    }

    @Test
    fun holdsTheUserPropertiesUntilStart() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val directory = folder.newFolder()
        val store = EventStore(File(directory, "events"))
        val transport = FakeTransport()
        val sender = Sender(executor, store, transport, "QH4X7KD2MZB6JW3RNT5YPVLC2E", { "" }, "") { launchedAt }
        val popups = PopupScheduler(executor, load = { _, loaded -> loaded(null) }) { _, _, _ -> }
        val client = Client(store, sender, popups, File(directory, "condition_event_names"))
        val plan = UserProperty.newBuilder().setName("plan").setStringValue("free").setSetAtMs(launchedAt).build()

        var storedBeforeStart = listOf<UserProperty>()
        executor.submit(
            Runnable {
                client.setUserProperty(plan)
                storedBeforeStart = store.userProperties.toList()
                client.start("u-1001")
            },
        ).get()

        assertEquals(emptyList<UserProperty>(), storedBeforeStart)
        assertEquals(listOf(listOf(plan)), transport.requests.map { it.userPropertiesList })
    }
}
