package madeleine

import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Popup

// A popup is shown again after 1 day at the earliest, so after 24 hours the records of the delivery server decide whether to show it again.
private const val SHOWN_POPUP_MEMORY_MS = 24 * 60 * 60 * 1000L

/**
 * Shows each popup that the delivery server decided for an event when the given time has passed since that event occurred
 * and its image has loaded, if no screen view has occurred since the event. A screen shows at most one popup,
 * and no screen shows one while popups are suppressed.
 *
 * Call its methods only on the thread of [executor].
 */
internal class PopupScheduler(
    private val executor: ScheduledExecutorService,
    private val now: () -> Long = System::currentTimeMillis,
    /**
     * Requests the image of a popup, and calls the given function on the thread of [executor] with the received bytes,
     * or with null if the popup has no image or the request fails.
     */
    private val load: (Popup, (ByteArray?) -> Unit) -> Unit,
    /**
     * Draws a popup with its image. It calls the given function with popup_impression, popup_click and popup_close
     * as the user sees and handles the popup.
     */
    private val show: (Popup, ByteArray?, (String) -> Unit) -> Unit,
) {
    /** A popup that waits for its delay and its image. */
    private class Waiting(val popup: Popup, val holdout: Boolean) {
        var due = false
        var loaded = false
        var image: ByteArray? = null
    }

    /** Measures an interaction with a popup: the event name and the popup ID. */
    var track: (String, String) -> Unit = { _, _ -> }

    /** Writes a message to the developer log. */
    var log: (String) -> Unit = {}

    // Remember the occurrence time of each event on the screen in front, by event ID.
    private val screenEvents = mutableMapOf<String, Long>()
    private var shownOnScreen = false
    private var waiting: Waiting? = null
    private var timer: ScheduledFuture<*>? = null
    private val suppressing = mutableSetOf<String>()

    // The same popup can arrive on the next screen before the delivery server records the popup_impression or popup_holdout,
    // so remember when each popup was shown (Unix time in milliseconds) while the app runs.
    private val shown = mutableMapOf<String, Long>()

    /** Discards the popups of the previous screen. Call it before the screen view of the new screen occurs. */
    fun screenChanged() {
        timer?.cancel(false)
        timer = null
        waiting = null
        screenEvents.clear()
        shownOnScreen = false
    }

    /** Receives an event that occurred on the screen in front. */
    fun eventOccurred(id: String, occurredAtMs: Long) {
        screenEvents[id] = occurredAtMs
    }

    /**
     * Loads the image of each popup in [response] triggered by an event on the screen in front at once,
     * and shows the popup when its delay has passed since the event occurred and the image has loaded.
     * If a popup is waiting to be shown, a later one replaces it. While popups are suppressed, it discards the popups.
     */
    fun receive(response: CollectResponse) {
        for (decision in response.decisionsList) {
            val occurredAtMs = screenEvents[decision.eventId]
            if (shownOnScreen || occurredAtMs == null || !decision.hasPopup() || shownRecently(decision.popup.popupId)) {
                continue
            }
            if (suppressing.isNotEmpty()) {
                logDiscarded(decision.popup.popupId)
                continue
            }
            timer?.cancel(false)
            timer = null
            val next = Waiting(decision.popup, decision.holdout)
            waiting = next
            val wait = occurredAtMs + decision.delayMs.toLong() - now()
            if (wait <= 0) {
                next.due = true
            } else {
                timer = executor.schedule(
                    {
                        next.due = true
                        displayIfReady(next)
                    },
                    wait,
                    TimeUnit.MILLISECONDS,
                )
            }
            load(decision.popup) { image ->
                next.image = image
                next.loaded = true
                displayIfReady(next)
            }
        }
    }

    /** Suppresses popups until [endSuppression] is called with every [id] passed here, and discards the popup waiting to be shown. */
    fun startSuppression(id: String) {
        suppressing.add(id)
        val discarded = waiting ?: return
        timer?.cancel(false)
        timer = null
        waiting = null
        logDiscarded(discarded.popup.popupId)
    }

    /** Removes [id] from the identifiers that suppress popups. */
    fun endSuppression(id: String) {
        suppressing.remove(id)
    }

    private fun logDiscarded(popupId: String) {
        log("discarded the popup $popupId because popups are suppressed for ${suppressing.sorted().joinToString()}")
    }

    /** Reports whether the app showed the popup whose ID is [popupId] within the past 24 hours. */
    private fun shownRecently(popupId: String): Boolean {
        val shownAtMs = shown[popupId] ?: return false
        return now() - shownAtMs < SHOWN_POPUP_MEMORY_MS
    }

    /** Displays [candidate] if it still waits on the screen in front, its delay has passed and its image has loaded. */
    private fun displayIfReady(candidate: Waiting) {
        if (waiting !== candidate || !candidate.due || !candidate.loaded) {
            return
        }
        waiting = null
        timer = null
        shownOnScreen = true
        val popup = candidate.popup
        shown[popup.popupId] = now()
        // Treat a held-out popup like a shown one up to this point, so that the control group differs only in not seeing it.
        if (candidate.holdout) {
            track("popup_holdout", popup.popupId)
            return
        }
        show(popup, candidate.image) { name -> executor.execute { track(name, popup.popupId) } }
    }
}
