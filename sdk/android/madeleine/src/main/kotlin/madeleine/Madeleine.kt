package madeleine

import android.app.Activity
import android.app.Application
import android.net.ConnectivityManager
import android.net.Network
import android.content.pm.PackageManager
import android.os.Build
import android.os.Bundle
import android.os.LocaleList
import android.util.Log
import androidx.lifecycle.DefaultLifecycleObserver
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.ProcessLifecycleOwner
import java.io.File
import java.lang.ref.WeakReference
import java.util.Date
import java.util.concurrent.Executors
import java.util.concurrent.ScheduledExecutorService
import madeleine.v1.Collect.UserProperty
import madeleine.v1.Collect.Value

/** The SDK that an Android app embeds to send users' actions to the delivery server as events, and to show the popups that the delivery server decides. */
object Madeleine {
    private const val TAG = "madeleine"

    @Volatile private var client: Client? = null
    @Volatile private var popups: PopupScheduler? = null
    private lateinit var executor: ScheduledExecutorService

    /**
     * Prepares the SDK. Call it once on the main thread in Application.onCreate, before the first Activity appears.
     *
     * The SDK holds the events until the app calls [start].
     *
     * @param serverUrl The origin under which the delivery server receives /madeleine/, such as https://www.example.com.
     * @param measuresScreenViews Whether the SDK measures a screen view each time another Activity comes to the front.
     *   Turn it off in apps that switch screens within one Activity, and call [trackScreenView] instead.
     */
    @JvmStatic
    @JvmOverloads
    fun configure(application: Application, serverUrl: String, measuresScreenViews: Boolean = true) {
        if (client != null) {
            return
        }
        // A visitor ID restored to a new device would be shared with the old device, so keep it out of backups.
        val directory = File(application.noBackupFilesDir, "madeleine").apply { mkdirs() }
        executor = Executors.newSingleThreadScheduledExecutor()
        val store = EventStore(File(directory, "events"))
        val sender = Sender(
            executor,
            store,
            HttpTransport(serverUrl),
            VisitorId.load(directory),
            language = { LocaleList.getDefault().get(0).toLanguageTag() },
            appVersion = appVersion(application),
        )
        val screens = ScreenTracker(measuresScreenViews) { screenName ->
            val now = System.currentTimeMillis()
            executor.execute { this.client?.recordScreenView(screenName, now) }
        }
        val dialog = PopupDialog(serverUrl) { screens.front }
        val popups = PopupScheduler(
            executor,
            load = { popup, loaded -> dialog.load(popup) { image -> executor.execute { loaded(image) } } },
            show = { popup, image, track -> dialog.show(popup, image, track) },
        )
        popups.log = { message -> Log.i(TAG, message) }
        val client = Client(store, sender, popups, File(directory, "condition_event_names"))
        this.client = client
        this.popups = popups
        application.registerActivityLifecycleCallbacks(screens)

        // Send the events that remain from when the device was offline as soon as it connects.
        val connectivity = application.getSystemService(ConnectivityManager::class.java)
        connectivity.registerDefaultNetworkCallback(object : ConnectivityManager.NetworkCallback() {
            override fun onAvailable(network: Network) {
                executor.execute { client.send() }
            }
        })
        // Send without waiting for the batch when the app moves to the background, because the OS can stop it there.
        ProcessLifecycleOwner.get().lifecycle.addObserver(object : DefaultLifecycleObserver {
            override fun onStop(owner: LifecycleOwner) {
                executor.execute { client.send() }
            }
        })
    }

    /**
     * Starts sending events. Call it at every launch, after the app knows whether a user is logged in.
     *
     * @param userId The user ID that the app assigned to the logged-in user, or null if no one is logged in.
     *   The delivery server uses it without verifying it, so use an ID that is hard to guess.
     */
    @JvmStatic
    fun start(userId: String?) {
        val client = client ?: return
        executor.execute { client.start(userId.orEmpty()) }
    }

    /** Changes the user ID attached to subsequent events. Call it when the user logs in, and with null when the user logs out. */
    @JvmStatic
    fun setUserId(userId: String?) {
        val client = client ?: return
        executor.execute { client.setUserId(userId.orEmpty()) }
    }

    /**
     * Sets a user property, an attribute of the user such as the plan, which popups can use in their delivery conditions.
     * Call it when the app learns or changes the attribute, such as when the user logs in or changes the plan.
     *
     * @param name A name that starts with a letter and has up to 40 letters, digits and underscores.
     * @param value A String of up to 100 characters, a number or a java.util.Date, or null to clear the value.
     *   The delivery server ignores other names and values.
     */
    @JvmStatic
    fun setUserProperty(name: String, value: Any?) {
        val client = client ?: return
        val property = UserProperty.newBuilder().setName(name).setSetAtMs(System.currentTimeMillis())
        when (value) {
            is String -> property.setStringValue(value)
            is Number -> property.setNumberValue(value.toDouble())
            is Date -> property.setTimeValueMs(value.time)
            null -> {}
            else -> {
                Log.w(TAG, "the user property $name is not a string, a number or a Date")
                return
            }
        }
        val built = property.build()
        executor.execute { client.setUserProperty(built) }
    }

    /**
     * Starts suppressing popups, such as while a payment sheet is open. While any suppression continues,
     * the SDK discards the popups that arrive and sends neither popup_impression nor popup_holdout.
     * It can be called before [start], and the suppression lasts until [endPopupSuppression] is called with the same [id]
     * or the app exits.
     *
     * @param id An identifier of the suppression, such as checkout_sheet. Include the name of the component,
     *   so that another component that ends its own suppression does not end this one.
     */
    @JvmStatic
    fun startPopupSuppression(id: String) {
        val popups = popups ?: return
        executor.execute { popups.startSuppression(id) }
    }

    /** Ends the suppression of popups that [startPopupSuppression] started with [id]. */
    @JvmStatic
    fun endPopupSuppression(id: String) {
        val popups = popups ?: return
        executor.execute { popups.endSuppression(id) }
    }

    /**
     * Measures a custom event. Names starting with popup_ are rejected, because the SDK uses them for popup interactions.
     *
     * @param params The event parameters. Each value is a String, an Int, a Long, a Float, a Double or a Boolean.
     */
    @JvmStatic
    @JvmOverloads
    fun track(name: String, params: Map<String, Any> = emptyMap()) {
        val client = client ?: return
        if (name.startsWith("popup_")) {
            Log.w(TAG, "the event name $name is reserved for popups")
            return
        }
        val now = System.currentTimeMillis()
        val converted = params.mapNotNull { (key, value) ->
            val message = toValue(value)
            if (message == null) {
                Log.w(TAG, "the parameter $key of $name is not a string, a number or a boolean")
            }
            message?.let { key to it }
        }.toMap()
        executor.execute { client.record(name, converted, now) }
    }

    /** Measures a screen view of the screen named [screenName]. Call it when a screen appears if the SDK does not measure screen views. */
    @JvmStatic
    fun trackScreenView(screenName: String) {
        val client = client ?: return
        val now = System.currentTimeMillis()
        executor.execute { client.recordScreenView(screenName, now) }
    }
}

/** Converts an event parameter that the app passes, or returns null if its type is not supported. */
internal fun toValue(value: Any): Value? = when (value) {
    is String -> Value.newBuilder().setStringValue(value).build()
    is Int -> Value.newBuilder().setIntValue(value.toLong()).build()
    is Long -> Value.newBuilder().setIntValue(value).build()
    is Float -> Value.newBuilder().setDoubleValue(value.toDouble()).build()
    is Double -> Value.newBuilder().setDoubleValue(value).build()
    is Boolean -> Value.newBuilder().setBoolValue(value).build()
    else -> null
}

/**
 * Keeps the Activity in front, on which the SDK shows popups. If [measuresScreenViews] is true, it calls back with the screen name
 * each time an Activity comes to the front that is another instance than the previous screen.
 *
 * An Activity also comes to the front when the app returns from the background or when a permission dialog closes.
 * The screen has not changed then, so it compares instances.
 */
private class ScreenTracker(
    private val measuresScreenViews: Boolean,
    private val onScreen: (String) -> Unit,
) : Application.ActivityLifecycleCallbacks {
    private var lastScreen = WeakReference<Activity>(null)

    /** The Activity in front. Read it only on the main thread. */
    val front: Activity?
        get() = lastScreen.get()

    override fun onActivityResumed(activity: Activity) {
        if (activity === lastScreen.get()) {
            return
        }
        lastScreen = WeakReference(activity)
        if (measuresScreenViews) {
            onScreen(activity.javaClass.simpleName)
        }
    }

    override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) {}

    override fun onActivityStarted(activity: Activity) {}

    override fun onActivityPaused(activity: Activity) {}

    override fun onActivityStopped(activity: Activity) {}

    override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) {}

    override fun onActivityDestroyed(activity: Activity) {}
}

/** Returns the versionName of the app, such as 3.2.1. */
private fun appVersion(application: Application): String {
    val packageManager = application.packageManager
    val info = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
        packageManager.getPackageInfo(application.packageName, PackageManager.PackageInfoFlags.of(0))
    } else {
        @Suppress("DEPRECATION")
        packageManager.getPackageInfo(application.packageName, 0)
    }
    return info.versionName ?: ""
}
