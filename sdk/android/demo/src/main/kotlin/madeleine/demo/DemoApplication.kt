package madeleine.demo

import android.app.Application
import madeleine.Madeleine

class DemoApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        Madeleine.configure(this, "http://10.0.2.2:8080")
        Madeleine.start(null)
    }
}
