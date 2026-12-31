package madeleine

import android.app.Activity
import android.app.Dialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Color
import android.graphics.Typeface
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.Looper
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.Window
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URI
import java.net.URISyntaxException
import java.util.concurrent.Executors
import madeleine.v1.Collect.Popup

/**
 * Loads the image of a popup, and draws the modal template of the popup in a Dialog:
 * the headline, the body, the image, the button and the close button.
 */
internal class PopupDialog(private val serverUrl: String, private val frontActivity: () -> Activity?) {
    private val main = Handler(Looper.getMainLooper())
    private val loader = Executors.newSingleThreadExecutor()

    /**
     * Requests the image of [popup] from the delivery server, and calls [loaded] with the received bytes,
     * or with null if the popup has no image or the request fails.
     */
    fun load(popup: Popup, loaded: (ByteArray?) -> Unit) {
        if (popup.imageUrl.isEmpty()) {
            loaded(null)
            return
        }
        loader.execute { loaded(request(popup.imageUrl)) }
    }

    /**
     * Shows [popup] with the image bytes [image] over the Activity in front.
     * [track] receives popup_impression, popup_click and popup_close.
     */
    fun show(popup: Popup, image: ByteArray?, track: (String) -> Unit) {
        // If the image cannot be decoded, draw the popup without it, as when it has no image.
        main.post { present(popup, image?.let { BitmapFactory.decodeByteArray(it, 0, it.size) }, track) }
    }

    private fun request(imageUrl: String): ByteArray? {
        val url = resolve(imageUrl) ?: return null
        val connection = try {
            url.toURL().openConnection() as HttpURLConnection
        } catch (e: IOException) {
            return null
        } catch (e: IllegalArgumentException) {
            // The URL is not absolute.
            return null
        }
        return try {
            connection.connectTimeout = TIMEOUT_MILLIS
            connection.readTimeout = TIMEOUT_MILLIS
            connection.inputStream.use { it.readBytes() }
        } catch (e: IOException) {
            null
        } finally {
            connection.disconnect()
        }
    }

    /** Joins a path, such as /madeleine/images/<hash>, to the origin of the delivery server. A URL stays as it is. */
    private fun resolve(url: String): URI? = try {
        URI(serverUrl).resolve(url)
    } catch (e: URISyntaxException) {
        null
    } catch (e: IllegalArgumentException) {
        null
    }

    private fun present(popup: Popup, image: Bitmap?, track: (String) -> Unit) {
        val activity = frontActivity() ?: return
        if (activity.isFinishing || activity.isDestroyed) {
            return
        }
        val dialog = Dialog(activity)
        dialog.requestWindowFeature(Window.FEATURE_NO_TITLE)
        // The back operation also closes the popup.
        dialog.setOnCancelListener { track("popup_close") }
        dialog.setCanceledOnTouchOutside(false)
        dialog.setContentView(card(activity, dialog, popup, image, track))
        dialog.window?.let { window ->
            window.setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
            window.setDimAmount(0.5f)
            val width = activity.resources.displayMetrics.widthPixels
            window.setLayout(minOf((width * 0.9).toInt(), dp(activity, 480)), WRAP_CONTENT)
        }
        dialog.show()
        track("popup_impression")
    }

    private fun card(activity: Activity, dialog: Dialog, popup: Popup, image: Bitmap?, track: (String) -> Unit): View {
        val card = FrameLayout(activity)
        card.background = GradientDrawable().apply {
            setColor(Color.WHITE)
            cornerRadius = dp(activity, 12).toFloat()
        }

        val content = LinearLayout(activity)
        content.orientation = LinearLayout.VERTICAL
        val padding = dp(activity, 24)
        content.setPadding(padding, padding, padding, padding)

        val headline = text(activity, popup.headline, 20f)
        headline.setTypeface(headline.typeface, Typeface.BOLD)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.P) {
            headline.isAccessibilityHeading = true
        }
        // Leave room for the close button at the top right.
        content.addView(headline, margins(activity, end = 40, bottom = 12))

        if (popup.body.isNotEmpty()) {
            content.addView(text(activity, popup.body, 16f), margins(activity, bottom = 16))
        }

        if (image != null) {
            val imageView = ImageView(activity)
            imageView.setImageBitmap(image)
            imageView.adjustViewBounds = true
            imageView.scaleType = ImageView.ScaleType.FIT_CENTER
            imageView.background = GradientDrawable().apply { cornerRadius = dp(activity, 8).toFloat() }
            imageView.clipToOutline = true
            content.addView(imageView, margins(activity, bottom = 16))
        }

        val button = Button(activity)
        button.text = popup.buttonLabel
        button.isAllCaps = false
        val color = if (popup.buttonColor.isEmpty()) ACCENT else rgb(popup.buttonColor)
        button.setTextColor(labelColor(color))
        button.setTextSize(TypedValue.COMPLEX_UNIT_SP, 16f)
        button.setTypeface(button.typeface, Typeface.BOLD)
        button.background = GradientDrawable().apply {
            setColor(color)
            cornerRadius = dp(activity, 8).toFloat()
        }
        button.setOnClickListener {
            track("popup_click")
            openButtonUrl(activity, popup.buttonUrl)
            dialog.dismiss()
        }
        content.addView(button, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT))

        val close = TextView(activity)
        close.text = "×"
        close.setTextColor(TEXT)
        close.setTextSize(TypedValue.COMPLEX_UNIT_SP, 24f)
        close.gravity = Gravity.CENTER
        close.contentDescription = "Close"
        close.setOnClickListener { dialog.cancel() }

        card.addView(content, FrameLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT))
        val closeSize = dp(activity, 32)
        card.addView(
            close,
            FrameLayout.LayoutParams(closeSize, closeSize, Gravity.TOP or Gravity.END).apply {
                topMargin = dp(activity, 12)
                marginEnd = dp(activity, 12)
            },
        )
        return card
    }

    /**
     * Opens the button URL, which can be a web page or a custom URL scheme that opens a screen of the app.
     * A path is a page of the website, so it is joined to the origin of the delivery server.
     */
    private fun openButtonUrl(activity: Activity, buttonUrl: String) {
        val url = resolve(buttonUrl) ?: return
        try {
            activity.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url.toString())))
        } catch (e: ActivityNotFoundException) {
            // No app on the device opens this URL scheme.
        }
    }

    private fun text(activity: Activity, value: String, sizeSp: Float): TextView {
        val view = TextView(activity)
        view.text = value
        view.setTextColor(TEXT)
        view.setTextSize(TypedValue.COMPLEX_UNIT_SP, sizeSp)
        return view
    }

    private fun margins(activity: Activity, end: Int = 0, bottom: Int = 0) =
        LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply {
            marginEnd = dp(activity, end)
            bottomMargin = dp(activity, bottom)
        }

    private fun dp(activity: Activity, value: Int): Int =
        TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, value.toFloat(), activity.resources.displayMetrics).toInt()

    private companion object {
        val TEXT = Color.rgb(0x1f, 0x1f, 0x1d)
        val ACCENT = Color.rgb(0xff, 0xd4, 0x00)
        const val TIMEOUT_MILLIS = 10_000
    }
}
