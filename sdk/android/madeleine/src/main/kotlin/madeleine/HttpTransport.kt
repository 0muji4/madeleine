package madeleine

import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors

/** Sends request bodies to the path for apps on the delivery server with HttpURLConnection. */
internal class HttpTransport(serverUrl: String) : Transport {
    private val endpoint = URL(serverUrl.trimEnd('/') + "/madeleine/app/v1/events")
    // Send on a thread other than the one that handles the app's screens.
    private val executor = Executors.newSingleThreadExecutor()

    override fun post(body: ByteArray, completion: (HttpResponse?) -> Unit) {
        executor.execute { completion(request(body)) }
    }

    private fun request(body: ByteArray): HttpResponse? {
        val connection = endpoint.openConnection() as HttpURLConnection
        return try {
            connection.requestMethod = "POST"
            connection.doOutput = true
            connection.connectTimeout = TIMEOUT_MILLIS
            connection.readTimeout = TIMEOUT_MILLIS
            connection.setRequestProperty("Content-Type", "application/protobuf")
            connection.setFixedLengthStreamingMode(body.size)
            connection.outputStream.use { it.write(body) }
            val status = connection.responseCode
            val stream = if (status < 400) connection.inputStream else connection.errorStream
            val responseBody = stream?.use { it.readBytes() } ?: ByteArray(0)
            val retryAfterSeconds = connection.getHeaderField("Retry-After")?.toLongOrNull() ?: 0
            HttpResponse(status, maxOf(retryAfterSeconds, 0) * 1_000, responseBody)
        } catch (e: IOException) {
            null
        } finally {
            connection.disconnect()
        }
    }

    private companion object {
        const val TIMEOUT_MILLIS = 10_000
    }
}
