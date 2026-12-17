package madeleine

import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import madeleine.v1.Collect.Event

/**
 * Keeps the events not yet sent, in order of occurrence, in a file, so that they remain after the app stops.
 *
 * The file holds the events as length-delimited messages. Use it only on one thread.
 */
internal class EventStore(private val file: File) {
    private val stored = mutableListOf<Event>()
    val events: List<Event>
        get() = stored

    init {
        if (file.exists()) {
            file.inputStream().buffered().use { input ->
                // If the app stopped while it appended an event, the last message is cut off, so keep the events read up to it.
                while (true) {
                    val event = try {
                        Event.parseDelimitedFrom(input)
                    } catch (e: IOException) {
                        null
                    } ?: break
                    stored.add(event)
                }
            }
        }
    }

    /** Adds an event to the end of the file. */
    fun append(event: Event) {
        stored.add(event)
        try {
            FileOutputStream(file, true).use { event.writeDelimitedTo(it) }
        } catch (e: IOException) {
            // When the storage is full, keep the event only in memory.
        }
    }

    /** Removes the events whose IDs are in [ids], and rewrites the file with the rest. */
    fun remove(ids: Set<String>) {
        if (ids.isEmpty()) {
            return
        }
        stored.removeAll { it.eventId in ids }
        // Replace the file at once, so that the events remain even if the app stops while it writes.
        val temporary = File(file.path + ".tmp")
        try {
            temporary.outputStream().buffered().use { output -> stored.forEach { it.writeDelimitedTo(output) } }
            temporary.renameTo(file)
        } catch (e: IOException) {
            // When the storage is full, the file keeps the removed events, and the delivery server records them once.
        }
    }
}
