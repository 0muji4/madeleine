package madeleine.demo

import android.app.Activity
import android.os.Bundle
import android.widget.Button

class DetailActivity : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(Button(this).apply {
            text = "Back to home"
            setOnClickListener { finish() }
        })
    }
}
