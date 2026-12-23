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
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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
        val scheduler = PopupScheduler(executor, { viewedAt + 15_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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
    fun leavesAShownPopupToTheDeliveryServerAfter24Hours() {
        val shownAt = viewedAt + 5_000
        val tests = listOf(
            Triple("a millisecond before 24 hours", 24 * 60 * 60 * 1000L - 1, listOf(sale)),
            Triple("exactly 24 hours", 24 * 60 * 60 * 1000L, listOf(sale, sale)),
        )
        for ((name, elapsedMs, want) in tests) {
            val executor = Executors.newSingleThreadScheduledExecutor()
            var clock = shownAt
            val shown = mutableListOf<Popup>()
            val scheduler = PopupScheduler(executor, { clock }, { _, loaded -> loaded(null) }) { popup, _, _ ->
                shown.add(popup)
            }
            val first = CollectResponse.newBuilder()
                .addDecisions(
                    PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
                )
                .build()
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
                    clock = shownAt + elapsedMs
                    scheduler.screenChanged()
                    scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", clock - 5_000)
                    scheduler.receive(second)
                },
            ).get()

            assertEquals(name, want, shown)
        }
    }

    @Test
    fun measuresAHeldOutPopupWithoutShowingIt() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val tracked = mutableListOf<List<String>>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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

    @Test
    fun showsAPopupWithItsImageWhenTheImageHasLoaded() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val banner = Popup.newBuilder()
            .setPopupId("0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21")
            .setHeadline("Year-end sale now on")
            .setImageUrl("/madeleine/images/9f2c4e7a1b3d5f8e0a6c2b4d7e9f1a3c5b7d9e2f4a6c8b0d1e3f5a7c9b2d4e6f")
            .setButtonLabel("Shop the sale")
            .setButtonUrl("/sale")
            .build()
        val png = byteArrayOf(0x89.toByte(), 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A)
        var loading: ((ByteArray?) -> Unit)? = null
        val shown = mutableListOf<Popup>()
        val shownImages = mutableListOf<ByteArray?>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loading = loaded }) { popup, image, _ ->
            shown.add(popup)
            shownImages.add(image)
        }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(banner).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(response)
                loading?.invoke(png)
            },
        ).get()

        assertEquals(listOf(banner), shown)
        assertEquals(listOf(png), shownImages)
    }

    @Test
    fun discardsAPopupWhoseScreenChangedWhileItsImageLoads() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        var loading: ((ByteArray?) -> Unit)? = null
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loading = loaded }) { popup, _, _ ->
            shown.add(popup)
        }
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
                scheduler.screenChanged()
                loading?.invoke(null)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shown)
    }

    @Test
    fun loadsTheImageOfAHeldOutPopupAndMeasuresItOnlyOnItsScreen() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val requested = mutableListOf<String>()
        var loading: ((ByteArray?) -> Unit)? = null
        val tracked = mutableListOf<List<String>>()
        val scheduler = PopupScheduler(
            executor,
            { viewedAt + 5_000 },
            { popup, loaded ->
                requested.add(popup.popupId)
                loading = loaded
            },
        ) { _, _, _ -> }
        scheduler.track = { name, popupId -> tracked.add(listOf(name, popupId)) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder()
                    .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
                    .setPopup(sale)
                    .setDelayMs(5_000)
                    .setHoldout(true),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(response)
                scheduler.screenChanged()
                loading?.invoke(null)
            },
        ).get()

        assertEquals(listOf("0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21"), requested)
        assertEquals(emptyList<List<String>>(), tracked)
    }

    @Test
    fun doesNotShowAPopupBeforeItsDelayHasPassed() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 2_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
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

        assertEquals(emptyList<Popup>(), shown)
    }

    @Test
    fun waitsForTheImageAfterTheDelayHasPassed() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        var loading: ((ByteArray?) -> Unit)? = null
        val shown = mutableListOf<Popup>()
        var shownBeforeTheImage = listOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 4_950 }, { _, loaded -> loading = loaded }) { popup, _, _ ->
            shown.add(popup)
        }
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
        // Let the remaining 50 ms of the delay pass.
        Thread.sleep(200)
        executor.submit(
            Runnable {
                shownBeforeTheImage = shown.toList()
                loading?.invoke(null)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shownBeforeTheImage)
        assertEquals(listOf(sale), shown)
    }

    @Test
    fun discardsThePopupWaitingForItsImageWhenTheSuppressionStarts() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        var loading: ((ByteArray?) -> Unit)? = null
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loading = loaded }) { popup, _, _ ->
            shown.add(popup)
        }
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
                scheduler.startSuppression("checkout_sheet")
                scheduler.endSuppression("checkout_sheet")
                loading?.invoke(null)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shown)
    }

    @Test
    fun showsAPopupDiscardedDuringTheSuppressionOnTheNextScreen() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 15_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
        val first = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()
        val second = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d").setPopup(sale).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.startSuppression("checkout_sheet")
                scheduler.receive(first)
                scheduler.endSuppression("checkout_sheet")
                scheduler.screenChanged()
                scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", viewedAt + 10_000)
                scheduler.receive(second)
            },
        ).get()

        assertEquals(listOf(sale), shown)
    }

    @Test
    fun measuresNoHeldOutPopupThatArrivesDuringTheSuppression() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val tracked = mutableListOf<List<String>>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { _, _, _ -> }
        scheduler.track = { name, popupId -> tracked.add(listOf(name, popupId)) }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder()
                    .setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c")
                    .setPopup(sale)
                    .setDelayMs(5_000)
                    .setHoldout(true),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.startSuppression("checkout_sheet")
                scheduler.receive(response)
            },
        ).get()

        assertEquals(emptyList<List<String>>(), tracked)
    }

    @Test
    fun showsAPopupWhenNoIdentifierThatSuppressesPopupsRemains() {
        data class Case(val name: String, val starts: List<String>, val ends: List<String>, val want: List<Popup>)
        val tests = listOf(
            Case("another identifier remains", listOf("tie_up_page", "checkout_sheet"), listOf("checkout_sheet"), emptyList()),
            Case(
                "the suppression started twice with one identifier is ended once",
                listOf("checkout_sheet", "checkout_sheet"),
                listOf("checkout_sheet"),
                listOf(sale),
            ),
        )
        for (tt in tests) {
            val executor = Executors.newSingleThreadScheduledExecutor()
            val shown = mutableListOf<Popup>()
            val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
                shown.add(popup)
            }
            val response = CollectResponse.newBuilder()
                .addDecisions(
                    PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
                )
                .build()

            executor.submit(
                Runnable {
                    tt.starts.forEach(scheduler::startSuppression)
                    tt.ends.forEach(scheduler::endSuppression)
                    scheduler.screenChanged()
                    scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                    scheduler.receive(response)
                },
            ).get()

            assertEquals(tt.name, tt.want, shown)
        }
    }

    @Test
    fun keepsSuppressingPopupsOnTheNextScreen() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val shown = mutableListOf<Popup>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, loaded -> loaded(null) }) { popup, _, _ ->
            shown.add(popup)
        }
        val response = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()

        executor.submit(
            Runnable {
                scheduler.startSuppression("checkout_sheet")
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.receive(response)
            },
        ).get()

        assertEquals(emptyList<Popup>(), shown)
    }

    @Test
    fun logsTheIdentifiersThatSuppressPopupsWhenItDiscardsAPopup() {
        val executor = Executors.newSingleThreadScheduledExecutor()
        val logged = mutableListOf<String>()
        val scheduler = PopupScheduler(executor, { viewedAt + 5_000 }, { _, _ -> }) { _, _, _ -> }
        scheduler.log = { message -> logged.add(message) }
        val first = CollectResponse.newBuilder()
            .addDecisions(
                PopupDecision.newBuilder().setEventId("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c").setPopup(sale).setDelayMs(5_000),
            )
            .build()
        val second = CollectResponse.newBuilder()
            .addDecisions(PopupDecision.newBuilder().setEventId("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d").setPopup(coupon))
            .build()
        val want = listOf(
            "discarded the popup 0193b6e2-5f0a-4d1e-9c3b-2a7f8e6d4c21 because popups are suppressed for tie_up_page",
            "discarded the popup 7a1f3c5e-9b2d-4e6f-8a0c-1d3e5f7a9b2c because popups are suppressed for checkout_sheet, tie_up_page",
        )

        executor.submit(
            Runnable {
                scheduler.screenChanged()
                scheduler.eventOccurred("0b8e5f3c-6a1d-4f2e-9c7b-3d5a8e1f2b4c", viewedAt)
                scheduler.eventOccurred("5d2c9a7e-3b4f-4e1a-8d6c-2f9b7e5a1c3d", viewedAt + 3_000)
                scheduler.receive(first)
                scheduler.startSuppression("tie_up_page")
                scheduler.startSuppression("checkout_sheet")
                scheduler.receive(second)
            },
        ).get()

        assertEquals(want, logged)
    }
}
