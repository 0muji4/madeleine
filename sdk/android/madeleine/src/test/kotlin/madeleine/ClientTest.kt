package madeleine

import java.io.File
import java.util.concurrent.Executors
import madeleine.v1.Collect.Event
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
        val sender = Sender(executor, store, FakeTransport(), "QH4X7KD2MZB6JW3RNT5YPVLC2E") { launchedAt }
        val client = Client(store, sender, File(directory, "condition_event_names"))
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
        val sender = Sender(executor, store, FakeTransport(), "QH4X7KD2MZB6JW3RNT5YPVLC2E") { launchedAt }
        val client = Client(store, sender, File(directory, "condition_event_names"))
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
}
