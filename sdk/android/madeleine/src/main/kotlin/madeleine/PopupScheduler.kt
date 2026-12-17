package madeleine

import java.util.concurrent.ScheduledExecutorService
import java.util.concurrent.ScheduledFuture
import java.util.concurrent.TimeUnit
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Popup

/**
 * Shows each popup that the delivery server decided for an event when the given time has passed since that event occurred,
 * if no screen view has occurred since the event. A screen shows at most one popup.
 *
 * Call its methods only on the thread of [executor].
 */
internal class PopupScheduler(
    private val executor: ScheduledExecutorService,
    private val now: () -> Long = System::currentTimeMillis,
    /** Draws a popup. It calls the given function with popup_impression, popup_click and popup_close as the user sees and handles the popup. */
    private val show: (Popup, (String) -> Unit) -> Unit,
) {
    /** Measures an interaction with a popup: the event name and the popup ID. */
    var track: (String, String) -> Unit = { _, _ -> }

    // Remember the occurrence time of each event on the screen in front, by event ID.
    private val screenEvents = mutableMapOf<String, Long>()
    private var shownOnScreen = false
    private var timer: ScheduledFuture<*>? = null

    // The same popup can arrive on the next screen before the delivery server records the popup_impression or popup_holdout,
    // so remember the shown IDs while the app runs.
    private val shown = mutableSetOf<String>()

    /** Discards the popups of the previous screen. Call it before the screen view of the new screen occurs. */
    fun screenChanged() {
        timer?.cancel(false)
        timer = null
        screenEvents.clear()
        shownOnScreen = false
    }

    /** Receives an event that occurred on the screen in front. */
    fun eventOccurred(id: String, occurredAtMs: Long) {
        screenEvents[id] = occurredAtMs
    }

    /**
     * Shows each popup in [response] triggered by an event on the screen in front when its delay has passed since the event occurred.
     * If it arrives after that time, it shows the popup at once. If a popup is waiting to be shown, a later one replaces it.
     */
    fun receive(response: CollectResponse) {
        for (decision in response.decisionsList) {
            val occurredAtMs = screenEvents[decision.eventId]
            if (shownOnScreen || occurredAtMs == null || !decision.hasPopup() || decision.popup.popupId in shown) {
                continue
            }
            timer?.cancel(false)
            timer = null
            val wait = occurredAtMs + decision.delayMs.toLong() - now()
            if (wait <= 0) {
                display(decision.popup, decision.holdout)
                continue
            }
            timer = executor.schedule({ display(decision.popup, decision.holdout) }, wait, TimeUnit.MILLISECONDS)
        }
    }

    private fun display(popup: Popup, holdout: Boolean) {
        timer = null
        shownOnScreen = true
        shown.add(popup.popupId)
        // Treat a held-out popup like a shown one up to this point, so that the control group differs only in not seeing it.
        if (holdout) {
            track("popup_holdout", popup.popupId)
            return
        }
        show(popup) { name -> executor.execute { track(name, popup.popupId) } }
    }
}
