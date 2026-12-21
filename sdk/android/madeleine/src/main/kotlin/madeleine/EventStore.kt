package madeleine

import com.google.protobuf.MessageLite
import com.google.protobuf.Parser
import java.io.File
import java.io.FileOutputStream
import java.io.IOException
import madeleine.v1.Collect.Event
import madeleine.v1.Collect.UserProperty

/**
 * Keeps the events and the user properties not yet sent, each in a file, so that they remain after the app stops.
 *
 * The files hold the messages as length-delimited messages. Use it only on one thread.
 *
 * @param file The file of the events. The user properties are in the file user_properties next to it.
 */
internal class EventStore(private val file: File) {
    private val userPropertiesFile = File(file.parentFile, "user_properties")
    private val stored = readMessages(file, Event.parser())
    private val storedUserProperties = readMessages(userPropertiesFile, UserProperty.parser())

    /** The events in order of occurrence. */
    val events: List<Event>
        get() = stored

    /** The user properties in order of setting, at most one for each name. */
    val userProperties: List<UserProperty>
        get() = storedUserProperties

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
        writeMessages(file, stored)
    }

    /** Adds [property], and removes the property of the same name, whose value the delivery server would overwrite. */
    fun setUserProperty(property: UserProperty) {
        storedUserProperties.removeAll { it.name == property.name }
        storedUserProperties.add(property)
        writeMessages(userPropertiesFile, storedUserProperties)
    }

    /** Removes the user properties in [sent]. A property set again after it was sent remains. */
    fun removeUserProperties(sent: List<UserProperty>) {
        if (sent.isEmpty()) {
            return
        }
        storedUserProperties.removeAll { it in sent }
        writeMessages(userPropertiesFile, storedUserProperties)
    }
}

/**
 * Reads the length-delimited messages in [file].
 * If the app stopped while it appended a message, the last message is cut off, so it returns the messages read up to it.
 */
private fun <M : MessageLite> readMessages(file: File, parser: Parser<M>): MutableList<M> {
    val messages = mutableListOf<M>()
    if (!file.exists()) {
        return messages
    }
    file.inputStream().buffered().use { input ->
        while (true) {
            val message = try {
                parser.parseDelimitedFrom(input)
            } catch (e: IOException) {
                null
            } ?: break
            messages.add(message)
        }
    }
    return messages
}

/** Replaces [file] at once with [messages], so that the messages remain even if the app stops while it writes. */
private fun writeMessages(file: File, messages: List<MessageLite>) {
    val temporary = File(file.path + ".tmp")
    try {
        temporary.outputStream().buffered().use { output -> messages.forEach { it.writeDelimitedTo(output) } }
        temporary.renameTo(file)
    } catch (e: IOException) {
        // When the storage is full, the file keeps the removed messages, and the delivery server stores them once more.
    }
}
