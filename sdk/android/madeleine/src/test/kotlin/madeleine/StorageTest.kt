package madeleine

import java.io.File
import java.io.FileOutputStream
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.UserProperty
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class VisitorIdTest {
    @get:Rule val folder = TemporaryFolder()

    @Test
    fun generateReturnsTheFormatOfTheDeliveryServer() {
        val id = VisitorId.generate()

        assertTrue("VisitorId.generate() = $id", id.matches(Regex("[A-Z2-7]{26}")))
    }

    @Test
    fun loadReturnsTheStoredVisitorId() {
        val directory = folder.newFolder()

        val first = VisitorId.load(directory)
        val second = VisitorId.load(directory)

        assertEquals(first, second)
    }
}

class EventStoreTest {
    @get:Rule val folder = TemporaryFolder()

    @Test
    fun userPropertiesRemainAfterTheAppStops() {
        val file = File(folder.newFolder(), "events")
        val free = UserProperty.newBuilder().setName("plan").setStringValue("free").setSetAtMs(1_797_160_915_000).build()
        val premium = UserProperty.newBuilder().setName("plan").setStringValue("premium").setSetAtMs(1_797_160_916_000).build()
        val points = UserProperty.newBuilder().setName("points").setNumberValue(120.0).setSetAtMs(1_797_160_917_000).build()
        val store = EventStore(file)

        store.setUserProperty(free)
        store.setUserProperty(points)
        store.setUserProperty(premium)
        store.removeUserProperties(listOf(free, points))

        assertEquals(listOf(premium), EventStore(file).userProperties)
    }

    @Test
    fun eventsRemainAfterTheAppStops() {
        val file = File(folder.newFolder(), "events")
        val screenView = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setScreenName("ItemActivity")
            .build()
        val addToCart = Event.newBuilder()
            .setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d")
            .setName("add_to_cart")
            .setScreenName("ItemActivity")
            .build()
        val purchase = Event.newBuilder()
            .setEventId("9f4a1c6e-8d2b-4a7f-b3e5-6c1d9a2f8e7b")
            .setName("purchase")
            .setScreenName("CheckoutActivity")
            .build()
        val store = EventStore(file)

        store.append(screenView)
        store.append(addToCart)
        store.append(purchase)
        store.remove(setOf(addToCart.eventId))

        assertEquals(listOf(screenView, purchase), EventStore(file).events)
    }

    @Test
    fun keepsTheEventsBeforeAnEventCutOff() {
        val file = File(folder.newFolder(), "events")
        val screenView = Event.newBuilder()
            .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
            .setName("screen_view")
            .setScreenName("ItemActivity")
            .build()
        EventStore(file).append(screenView)
        // A length of 10 bytes followed by only 2 bytes, as when the app stops while it appends an event.
        FileOutputStream(file, true).use { it.write(byteArrayOf(10, 0x0a, 0x24)) }

        val store = EventStore(file)

        assertEquals(listOf(screenView), store.events)
    }
}
