package madeleine

import java.io.File
import java.security.SecureRandom

/** The ID that identifies one installation of the app. */
internal object VisitorId {
    /** The characters of the visitor IDs that the delivery server issues: uppercase letters and the digits 2 to 7. */
    private const val ALPHABET = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
    private val random = SecureRandom()

    /** Returns a new visitor ID of 26 random characters, in the same format as the delivery server's. */
    fun generate(): String = buildString { repeat(26) { append(ALPHABET[random.nextInt(ALPHABET.length)]) } }

    /** Returns the visitor ID stored in [directory]. If there is none, it stores a new one first. */
    fun load(directory: File): String {
        val file = File(directory, "visitor_id")
        if (file.exists()) {
            return file.readText()
        }
        val id = generate()
        // Replace the file at once, so that a cut-off visitor ID is never stored.
        val temporary = File(directory, "visitor_id.tmp")
        temporary.writeText(id)
        temporary.renameTo(file)
        return id
    }
}
