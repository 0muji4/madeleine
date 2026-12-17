package madeleine

import java.util.concurrent.Executors
import madeleine.v1.Collect.CollectResponse
import madeleine.v1.Collect.Popup
import madeleine.v1.Collect.PopupDecision
import org.junit.Assert.assertEquals
import org.junit.Test

class PopupSchedulerTest {
    private val viewedAt = 1_797_160_920_000L
    private val sale = Popup.newBuilder()
        .setPopupId("0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21")
        .setHeadline("Year-end sale now on")
        .setButtonLabel("Shop the sale")
        .setButtonUrl("/sale")
        .build()
    private val coupon = Popup.newBuilder()
        .setPopupId("7a1f3c5e-9b2d-4e6f-8a0c-1d3e5f7a9b2c")
        .setHeadline("A coupon for your cart")
        .setButtonLabel("Use the coupon")
        .setButtonUrl("myapp://cart")
        .build()

    @Test
    fun showsAPopupWhenItsDelayHasPassedSinceTheEvent() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }) { popup, _ -> shown.add(popup) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(response)
            },
        ).get()

        assertEquals(listOf(sale), shown)
    }

    @Test
    fun discardsThePopupsOfThePreviousScreen() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }) { popup, _ -> shown.add(popup) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.screenChanged()
                scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", viewedAt + 2_000)
                scheduler.receive(response)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shown)
    }

    @Test
    fun showsOnePopupOnAScreen() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }) { popup, _ -> shown.add(popup) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .addDecisions(PopupDecision.newBuilder().setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d").setPopup(coupon))
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", viewedAt + 3_000)
                scheduler.receive(response)
            },
        ).get()

        assertEquals(listOf(sale), shown)
    }

    @Test
    fun doesNotShowAShownPopupAgain() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 15_000 }) { popup, _ -> shown.add(popup) }
        val first = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()
        // The delivery server has not recorded the popup_impression yet, so it decides the same popup for the next screen.
        val second = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d").setPopup(sale).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(first)
                scheduler.screenChanged()
                scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", viewedAt + 10_000)
                scheduler.receive(second)
            },
        ).get()

        assertEquals(listOf(sale), shown)
    }

    @Test
    fun measuresAHeldOutPopupWithoutShowingIt() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val tracked = mutableListOf<List<String>>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }) { popup, _ -> shown.add(popup) }
        scheduler.track = { name, popupId -> tracked.add(listOf(name, popupId)) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder()
                    .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
                    .setPopup(Popup.newBuilder().setPopupId("0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"))
                    .setDelayMs(5_000)
                    .setHoldout(true),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(response)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shown)
        assertEquals(listOf(listOf("popup_holdout", "0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21")), tracked)
    }
}
