package madeleine

import java.io.File
import java.io.IOException
import java.util.UUID
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.UserProperty
import madeleine.v1.Collect.Value

/**
 * Creates events, holds them until the app calls start, and passes them to a [Sender] and a [PopupScheduler].
 *
 * Call its methods only on the thread of the executor of the [Sender].
 */
internal class Client(
    private val store: EventStore,
    private val sender: Sender,
    private val popups: PopupScheduler,
    /** The file that keeps the event names used in behavior conditions between launches. */
    private val conditionEventNamesFile: File,
) {
    // Until the app calls start, the SDK does not know whether a user is logged in, so it holds the events in memory.
    private var started = false
    private val held = mutableListOf<Event>()

    // The user properties set before start, which the delivery server would otherwise store for the visitor ID instead of the logged-in user.
    private val heldProperties = mutableListOf<UserProperty>()

    // Keep the user ID only in memory, because the app passes it at every launch.
    private var userId = ""
    private var screenName = ""
    private var conditionEventNames: Set<String> =
        if (conditionEventNamesFile.exists()) conditionEventNamesFile.readLines().toSet() else emptySet()

    init {
        sender.onResponse = ::received
        popups.track = { name, popupId ->
            val id = Value.newBuilder().setStringValue(popupId).build()
            record(name, mapOf("popup_id" to id), System.currentTimeMillis())
        }
    }

    /** Measures an event that occurred at [occurredAtMs] on the screen in front. */
    fun record(name: String, params: Map<String, Value>, occurredAtMs: Long) {
        val event = Event.newBuilder()
            .setEventId(UUID.randomUUID().toString())
            .setName(name)
            .putAllParams(params)
            .setOccurredAtMs(occurredAtMs)
            .setScreenName(screenName)
        popups.eventOccurred(event.eventId, occurredAtMs)
        if (!started) {
            held.add(event.build())
            return
        }
        store.append(event.setUserId(userId).build())
        // Send the events that can trigger the delivery server to decide on a popup without waiting to batch them, so that the display is not delayed.
        if (name == SCREEN_VIEW || name in conditionEventNames) {
            sender.sendWithoutWaiting()
        } else {
            sender.sendSoon()
        }
    }

    /** Measures a screen view, and attaches [name] to the events that occur until the next screen view. */
    fun recordScreenView(name: String, occurredAtMs: Long) {
        popups.screenChanged()
        screenName = name
        record(SCREEN_VIEW, emptyMap(), occurredAtMs)
    }

    /** Attaches [userId] to the events held so far and to later events, and sends the stored events and user properties. */
    fun start(userId: String) {
        this.userId = userId
        started = true
        held.forEach { store.append(it.toBuilder().setUserId(userId).build()) }
        held.clear()
        heldProperties.forEach(store::setUserProperty)
        heldProperties.clear()
        sender.send()
    }

    /** Stores [property] and sends it as soon as 0.5 seconds have passed since the previous request. */
    fun setUserProperty(property: UserProperty) {
        if (!started) {
            heldProperties.add(property)
            return
        }
        store.setUserProperty(property)
        sender.sendWithoutWaiting()
    }

    fun setUserId(userId: String) {
        this.userId = userId
    }

    /** Sends the stored events at once. */
    fun send() {
        sender.send()
    }

    private fun received(response: CollectResponse) {
        conditionEventNames = response.conditionEventNamesList.toSet()
        try {
            conditionEventNamesFile.writeText(response.conditionEventNamesList.joinToString("\n"))
        } catch (e: IOException) {
            // When the storage is full, the names are kept only in memory until the next launch.
        }
        popups.receive(response)
    }

    companion object {
        /** The event name that the SDK gives to screen views. */
        const val SCREEN_VIEW = "screen_view"
    }
}
