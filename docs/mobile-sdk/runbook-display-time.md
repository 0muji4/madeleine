# Runbook: Measuring the time to show a popup on a real device

## Preparation

Start the delivery server as in terminal 1 of "Start" in Runbook: Checking the SDKs with the demo apps, and connect the demo on the device to it as in "Running on a real Android device" there.

Run `mkdir -p /tmp/madeleine-timing`, and create `/tmp/madeleine-timing/timing.patch` with the following content. The patch adds logs for the measurement to the SDK, and makes "Log in" in the demo log in as a new user ID on every tap. The logs record the times t0 (the event occurs), t1 (the response of the delivery server arrives), t2 (the image finishes loading) and t3 (the popup is first drawn).

```diff
diff --git a/sdk/android/demo/src/main/kotlin/madeleine/demo/HomeActivity.kt b/sdk/android/demo/src/main/kotlin/madeleine/demo/HomeActivity.kt
index a483ca2..74fb8c8 100644
--- a/sdk/android/demo/src/main/kotlin/madeleine/demo/HomeActivity.kt
+++ b/sdk/android/demo/src/main/kotlin/madeleine/demo/HomeActivity.kt
@@ -29,7 +29,7 @@ class HomeActivity : Activity() {
         button("Add to cart") {
             Madeleine.track("add_to_cart", mapOf("item_id" to "A-1001", "price" to 2980))
         }
-        button("Log in") { Madeleine.setUserId("demo-member-7f31c9") }
+        button("Log in") { Madeleine.setUserId("timing-" + java.util.UUID.randomUUID()) }
         button("Log out") { Madeleine.setUserId(null) }
         button("Open detail") { startActivity(Intent(this, DetailActivity::class.java)) }
         setContentView(layout)
diff --git a/sdk/android/madeleine/src/main/kotlin/madeleine/Client.kt b/sdk/android/madeleine/src/main/kotlin/madeleine/Client.kt
index 165e661..fabef79 100644
--- a/sdk/android/madeleine/src/main/kotlin/madeleine/Client.kt
+++ b/sdk/android/madeleine/src/main/kotlin/madeleine/Client.kt
@@ -45,6 +45,9 @@ internal class Client(
             .putAllParams(params)
             .setOccurredAtMs(occurredAtMs)
             .setScreenName(screenName)
+        if (name == "add_to_cart") {
+            android.util.Log.d("madeleine-timing", "t0 event=${event.eventId} ms=$occurredAtMs")
+        }
         popups.eventOccurred(event.eventId, occurredAtMs)
         if (!started) {
             held.add(event.build())
diff --git a/sdk/android/madeleine/src/main/kotlin/madeleine/PopupDialog.kt b/sdk/android/madeleine/src/main/kotlin/madeleine/PopupDialog.kt
index 990aa56..5ec3805 100644
--- a/sdk/android/madeleine/src/main/kotlin/madeleine/PopupDialog.kt
+++ b/sdk/android/madeleine/src/main/kotlin/madeleine/PopupDialog.kt
@@ -109,6 +109,15 @@ internal class PopupDialog(private val serverUrl: String, private val frontActiv
             window.setLayout(minOf((width * 0.9).toInt(), dp(activity, 480)), WRAP_CONTENT)
         }
         dialog.show()
+        dialog.window?.decorView?.let { decor ->
+            var drawn = false
+            decor.viewTreeObserver.addOnDrawListener {
+                if (!drawn) {
+                    drawn = true
+                    android.util.Log.d("madeleine-timing", "t3 popup=${popup.popupId} ms=${System.currentTimeMillis()}")
+                }
+            }
+        }
         track("popup_impression")
     }
 
diff --git a/sdk/android/madeleine/src/main/kotlin/madeleine/PopupScheduler.kt b/sdk/android/madeleine/src/main/kotlin/madeleine/PopupScheduler.kt
index 99b505b..3b35a61 100644
--- a/sdk/android/madeleine/src/main/kotlin/madeleine/PopupScheduler.kt
+++ b/sdk/android/madeleine/src/main/kotlin/madeleine/PopupScheduler.kt
@@ -89,6 +89,7 @@ internal class PopupScheduler(
                 )
             }
             load(decision.popup) { image ->
+                android.util.Log.d("madeleine-timing", "t2 event=${decision.eventId} popup=${decision.popup.popupId} ms=${now()} bytes=${image?.size ?: 0}")
                 next.image = image
                 next.loaded = true
                 displayIfReady(next)
diff --git a/sdk/android/madeleine/src/main/kotlin/madeleine/Sender.kt b/sdk/android/madeleine/src/main/kotlin/madeleine/Sender.kt
index e66a26f..ef55143 100644
--- a/sdk/android/madeleine/src/main/kotlin/madeleine/Sender.kt
+++ b/sdk/android/madeleine/src/main/kotlin/madeleine/Sender.kt
@@ -123,6 +123,7 @@ internal class Sender(
     }
 
     private fun received(response: HttpResponse?, batch: List<Event>) {
+        val receivedAtMs = now()
         sending = false
         // If no response returned, it is unknown whether the request reached the delivery server, so retry.
         if (response == null || isRetryable(response.status)) {
@@ -145,6 +146,9 @@ internal class Sender(
                 // A 2xx response was returned, so the events were recorded.
                 return
             }
+            for (decision in collected.decisionsList) {
+                android.util.Log.d("madeleine-timing", "t1 event=${decision.eventId} popup=${decision.popup.popupId} ms=$receivedAtMs")
+            }
             onResponse(collected)
         }
     }
```

Create `/tmp/madeleine-timing/timing.py` with the following content. The script registers popups, runs 20 trials, ends the delivery and summarizes the results.

```python
import csv
import datetime
import os
import queue
import re
import statistics
import subprocess
import sys
import threading
import time

# adb uses the device in ANDROID_SERIAL when more than one device is connected.
OUT = os.path.dirname(os.path.abspath(__file__))


def run(*args, timeout=30):
    return subprocess.check_output(args, text=True, timeout=timeout).strip()


def adb(*args):
    return run("adb", *args)


def sql(query):
    return run("docker", "compose", "exec", "-T", "postgres", "psql",
               "-U", "madeleine", "-d", "madeleine", "-At", "-v", "ON_ERROR_STOP=1", "-c", query)


def path(mode, suffix):
    return os.path.join(OUT, mode + suffix)


def register(mode, image=None):
    now = datetime.datetime.now()
    title = "Android timing " + mode + " " + str(int(time.time()))
    fields = {
        "headline": title, "body": "Timing measurement",
        "button_label": "Continue", "button_url": "/detail",
        "platform": "android", "android_screen": "HomeActivity",
        "starts_at": (now - datetime.timedelta(minutes=5)).strftime("%Y-%m-%dT%H:%M"),
        "ends_at": (now + datetime.timedelta(days=1)).strftime("%Y-%m-%dT%H:%M"),
        "behavior_match": "all", "holdout_percent": "0",
        "condition_event_name": "add_to_cart", "condition_times": "1",
        "condition_comparison": "at_least", "condition_path": "",
        "condition_days": "", "condition_path_match": "exact",
    }
    args = ["curl", "-s", "-o", "/dev/null", "-w", "%{http_code}"]
    for key, value in fields.items():
        args.extend(["--form-string", key + "=" + value])
    if image:
        args.extend(["-F", "image=@" + image])
    status = run(*args, "http://localhost:8081/popups")
    if status != "303":
        raise RuntimeError("Registration failed: " + status)
    popup = sql("SELECT popup_id FROM popups WHERE headline = '" + title + "'")
    if not re.fullmatch(r"[0-9a-f-]{36}", popup):
        raise RuntimeError("Unexpected popup ID: " + popup)
    with open(path(mode, ".id"), "w") as f:
        f.write(popup + "\n" + str(os.path.getsize(image) if image else 0))
    print(mode, popup, flush=True)


def registered(mode):
    popup, size = open(path(mode, ".id")).read().split()
    if not re.fullmatch(r"[0-9a-f-]{36}", popup):
        raise RuntimeError("Unexpected popup ID: " + popup)
    return popup, int(size)


def expire(mode):
    popup, _ = registered(mode)
    print(sql("UPDATE popups SET ends_at = now() - interval '1 minute' WHERE popup_id = '"
              + popup + "' AND starts_at < now() - interval '1 minute'"), flush=True)


def button_centers():
    adb("shell", "uiautomator", "dump", "/sdcard/window.xml")
    screen = adb("exec-out", "cat", "/sdcard/window.xml")
    centers = {}
    for label in ("Log in", "Add to cart"):
        m = re.search(r'text="' + label + r'"[^>]*bounds="\[(\d+),(\d+)\]\[(\d+),(\d+)\]"', screen)
        if not m:
            raise RuntimeError("The button is not on the screen: " + label)
        x1, y1, x2, y2 = map(int, m.groups())
        centers[label] = (str((x1 + x2) // 2), str((y1 + y2) // 2))
    return centers


def launch():
    adb("shell", "am", "force-stop", "madeleine.demo")
    adb("shell", "am", "start", "-W", "-n", "madeleine.demo/.HomeActivity")
    time.sleep(0.5)


def measure(mode, count):
    popup, size = registered(mode)
    launch()
    centers = button_centers()
    logs = queue.Queue()
    process = subprocess.Popen(["adb", "logcat", "-T", "1", "-v", "raw", "-s", "madeleine-timing:D", "*:S"],
                               stdout=subprocess.PIPE, text=True, bufsize=1)

    def read():
        for line in process.stdout:
            logs.put(line.strip())
    threading.Thread(target=read, daemon=True).start()
    exists = os.path.exists(path(mode, ".csv"))
    try:
        with open(path(mode, ".csv"), "a", newline="") as out:
            writer = csv.writer(out)
            if not exists:
                writer.writerow(["event_id", "popup_id", "t0", "t1", "t2", "t3", "bytes"])
            successes = 0
            for attempt in range(count + 3):
                if successes >= count:
                    break
                launch()
                while not logs.empty():
                    logs.get_nowait()
                # Each trial logs in as a new user, because a user sees the same popup only once.
                adb("shell", "input", "tap", *centers["Log in"])
                adb("shell", "input", "tap", *centers["Add to cart"])
                event = None
                times = {}
                end = time.monotonic() + 15
                while time.monotonic() < end:
                    try:
                        line = logs.get(timeout=max(0.01, end - time.monotonic()))
                    except queue.Empty:
                        break
                    m = re.search(r"(t[0-3]) (.*)", line)
                    if not m:
                        continue
                    fields = dict(re.findall(r"(\w+)=([^ ]+)", m.group(2)))
                    stage = m.group(1)
                    if stage == "t0":
                        event = fields.get("event")
                        times = {"t0": int(fields["ms"])}
                    elif stage in ("t1", "t2") and fields.get("event") == event and fields.get("popup") == popup:
                        times[stage] = int(fields["ms"])
                        if stage == "t2":
                            times["bytes"] = int(fields["bytes"])
                    elif stage == "t3" and fields.get("popup") == popup and "t2" in times:
                        times["t3"] = int(fields["ms"])
                        break
                if not all(k in times for k in ("t0", "t1", "t2", "t3", "bytes")) or times["bytes"] != size:
                    print("Incomplete trial", attempt + 1, times, flush=True)
                    if successes == 0:
                        break
                    continue
                writer.writerow([event, popup, *(times[k] for k in ("t0", "t1", "t2", "t3", "bytes"))])
                out.flush()
                successes += 1
                print(mode, successes, times["t3"] - times["t0"], "ms", flush=True)
                adb("shell", "input", "keyevent", "4")
                time.sleep(1)
            print("Completed", mode, successes, "of", count, flush=True)
    finally:
        process.terminate()


def summary(mode):
    rows = list(csv.DictReader(open(path(mode, ".csv"))))
    parts = {
        "Round trip": lambda r: r["t1"] - r["t0"],
        "Image loading": lambda r: r["t2"] - r["t1"],
        "Drawing": lambda r: r["t3"] - max(r["t1"], r["t2"]),
        "Total": lambda r: r["t3"] - r["t0"],
    }
    times = [{k: int(r[k]) for k in ("t0", "t1", "t2", "t3", "bytes")} for r in rows]
    if times[0]["bytes"] == 0:
        del parts["Image loading"]
    print(mode, len(times), "trials")
    for name, part in parts.items():
        values = [part(t) for t in times]
        print(f"{name}: median {statistics.median(values)} ms, maximum {max(values)} ms")


if __name__ == "__main__":
    action, mode = sys.argv[1:3]
    if action == "register":
        register(mode, *sys.argv[3:4])
    elif action == "measure":
        measure(mode, int(sys.argv[3]))
    elif action == "summary":
        summary(mode)
    elif action == "expire":
        expire(mode)
    else:
        raise SystemExit("Unknown action: " + action)
```

Apply the patch at the root of the repository, and run the demo module on the device again from Android Studio.

```sh
git apply /tmp/madeleine-timing/timing.patch
```

To measure a popup with an image, prepare an image of up to 200KB (Table 1 of DD: Showing popups in apps used a PNG of 194,306 bytes). When both the device and an emulator are connected to the Mac, find the serial number of the device with `adb devices`, and run `export ANDROID_SERIAL=<serial number>`.

## Measurement

At the root of the repository, measure the popup without an image and then the popup with an image. A screen shows only one popup, so end the delivery of the popup without an image before you register the popup with an image.

```sh
python3 /tmp/madeleine-timing/timing.py register plain
python3 /tmp/madeleine-timing/timing.py measure plain 20
python3 /tmp/madeleine-timing/timing.py expire plain
python3 /tmp/madeleine-timing/timing.py register image <path of the image>
python3 /tmp/madeleine-timing/timing.py measure image 20
python3 /tmp/madeleine-timing/timing.py expire image
```

In each trial, the script stops and launches the demo, taps "Log in" and "Add to cart", reads t0 to t3 from logcat, and closes the popup with the back operation. The delivery server shows the same popup to a user only once, and the SDK remembers the popups that it showed while the app runs. So each trial logs in as a new user ID and launches the app again. Leave the device to the script until the measurement ends.

## Summary

```sh
python3 /tmp/madeleine-timing/timing.py summary plain
python3 /tmp/madeleine-timing/timing.py summary image
```

The script prints the median and the maximum of each part. The round trip is t1 − t0, the image loading is t2 − t1, the drawing is t3 − max(t1, t2), and the total is t3 − t0. Update Table 1 of DD: Showing popups in apps with these values.

## Cleanup

The CSV files of the measurement are in `/tmp/madeleine-timing`, so copy them elsewhere first to keep them. Stop terminal 1 with Control + C, and then run the following at the root of the repository.

```sh
git checkout -- sdk/android
docker compose stop
rm -r /tmp/madeleine-timing
```
