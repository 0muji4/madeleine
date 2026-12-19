package madeleine.demo

import android.app.Activity
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import android.view.WindowInsets
import android.widget.Button
import android.widget.LinearLayout
import madeleine.Madeleine

class HomeActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        val layout = LinearLayout(this).apply {
            orientation = LinearLayout.VERTICAL
        }
        layout.setOnApplyWindowInsetsListener { view, insets ->
            val bars = insets.getInsets(WindowInsets.Type.systemBars())
            view.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }
        fun button(title: String, action: () -> Unit) {
            layout.addView(Button(this).apply {
                text = title
                setOnClickListener { action() }
            })
        }
        button("Add to cart") {
            Madeleine.track("add_to_cart", mapOf("item_id" to "A-1001", "price" to 2980))
        }
        button("Log in") { Madeleine.setUserId("demo-member-7f31c9") }
        button("Log out") { Madeleine.setUserId(null) }
        button("Open detail") { startActivity(Intent(this, DetailActivity::class.java)) }
        setContentView(layout)
        if (checkSelfPermission(ACCESS_LOCAL_NETWORK) != PackageManager.PERMISSION_GRANTED) {
            requestPermissions(arrayOf(ACCESS_LOCAL_NETWORK), 0)
        }
    }

    private companion object {
        // Android 17 blocks connections to the local delivery server until the user allows this permission.
        const val ACCESS_LOCAL_NETWORK = "android.permission.ACCESS_LOCAL_NETWORK"
    }
}
