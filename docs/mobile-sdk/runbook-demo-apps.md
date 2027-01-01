# Runbook: Checking the SDKs with the demo apps

## Preparation (first time only)

Install Xcode and Android Studio. In the Device Manager of Android Studio, create an emulator of Android 17 (API level 37).

Start the delivery server, the emulator and adb directly from a terminal on the Mac and from Android Studio, with the permissions of your user on the Mac.

## Start

Terminal 1 (at the root of the repository):

```sh
docker compose up -d
until docker compose exec postgres pg_isready -h 127.0.0.1 -U madeleine; do sleep 1; done
TZ=Asia/Tokyo DATABASE_URL=postgres://madeleine:madeleine@localhost:5432/madeleine OPERATOR_ORIGIN=http://localhost:8081 WEBSITE_ORIGIN=http://localhost:5173 go run ./cmd/madeleine-server
```

iOS: Open `sdk/ios/demo/MadeleineDemo.xcodeproj` in Xcode, and run the MadeleineDemo scheme on an iOS Simulator.

Android: Open `sdk/android` in Android Studio, and run the demo module on the emulator. At launch, allow the access to devices on the local network.

Terminal 2 (at the root of the repository) shows the records. The steps below call the following two queries "the events query" and "the periods query".

```sh
docker compose exec postgres psql -U madeleine -d madeleine
```

```sql
-- The events query
SELECT visitor_id, name, screen_name, params, occurred_at, received_at FROM events ORDER BY received_at DESC LIMIT 10;
-- The periods query
SELECT visitor_id, started_at, ended_at, user_id FROM user_periods ORDER BY started_at DESC LIMIT 5;
```

## Checking the events

Perform the same steps on iOS and Android.

1. Launch the demo. With the events query, check that `screen_view` is recorded with the screen name `HomeViewController` on iOS or `HomeActivity` on Android. Note its `visitor_id`.
2. Tap "Add to cart". Check that `add_to_cart` is recorded with `item_id` `A-1001` and `price` `2980` in its params.
3. Tap "Log in", "Add to cart" and "Log out" in this order. With the periods query, check that there is a period with the `user_id` `demo-member-7f31c9`, followed by a period without a `user_id`.
4. Stop the delivery server in terminal 1 with Control + C, and tap "Add to cart" three times. Start the delivery server again with the same command, and wait 1 minute. The SDK retries a failed send at intervals of up to 60 seconds. Check that three `add_to_cart` events are recorded and that their `received_at` is after the restart of the delivery server.
5. Reinstall the demo. On iOS, delete the app on the home screen of the simulator. On Android, run `adb uninstall madeleine.demo`. Then run the demo again. Check that the `visitor_id` of `screen_view` differs from the one that you noted in step 1.

## Checking the popups

Log in to the operator pages as in [Quick start](../../README.md#quick-start), and register popups at http://localhost:8081/popups/new. For every popup, set the iOS screen name to `HomeViewController` and the Android screen name to `HomeActivity`, and set a delivery period that includes the current time. In the first row of the behavior conditions, enter `add_to_cart` as the event name and `1` as the count, and choose "At least".

A screen shows only one popup, so end the delivery of the previous popup before you register the next one. To end it, open the previous popup from the list at http://localhost:8081/popups, set the end of the delivery period to the current time, and save it. The delivery server also shows the same popup to a user only once. To show a popup again, reinstall the demo as in step 5 of the events, which makes a new visitor.

1. Register a popup without an image, with `/sale` as the button URL. Tap "Add to cart". Check that the popup appears and that `popup_impression` is recorded. Tap the close button, and check that `popup_close` is recorded.
2. Reinstall the demo, tap "Add to cart", and tap the button of the popup. Check that `popup_click` is recorded. On Android, the button URL opens in Chrome, so return to the demo before the next step.
3. Register a popup with an image that is 960 pixels wide and up to 200KB. Reinstall the demo and tap "Add to cart". Check that the card fits in the screen and that the headline and the close button are visible.

### Moving to another screen while the image loads

To delay the loading of the image, use the image uploaded in step 3, and delay only the requests for images by 5 seconds with a relay server.

Create `/tmp/madeleine-relay.py` with the following content, and run `python3 /tmp/madeleine-relay.py` in terminal 3.

```python
import http.server
import time
import urllib.error
import urllib.request

UPSTREAM = "http://localhost:8080"


class DelayImages(http.server.BaseHTTPRequestHandler):
    def forward(self):
        if self.path.startswith("/madeleine/images/"):
            time.sleep(5)
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length) if length else None
        request = urllib.request.Request(UPSTREAM + self.path, data=body, method=self.command)
        for name in ("Content-Type", "Cookie", "If-None-Match"):
            if self.headers.get(name):
                request.add_header(name, self.headers[name])
        try:
            response = urllib.request.urlopen(request)
        except urllib.error.HTTPError as error:
            response = error
        with response:
            data = response.read()
            self.send_response(response.status)
            for name, value in response.headers.items():
                if name.lower() not in ("transfer-encoding", "connection", "content-length"):
                    self.send_header(name, value)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    do_GET = do_POST = forward


http.server.ThreadingHTTPServer(("", 8090), DelayImages).serve_forever()
```

In a new terminal at the root of the repository, run the following to point the demos at the relay server, and then reinstall the demo.

```sh
sed -i '' 's#localhost:8080#localhost:8090#' sdk/ios/demo/MadeleineDemo/AppDelegate.swift
sed -i '' 's#10.0.2.2:8080#10.0.2.2:8090#' sdk/android/demo/src/main/kotlin/madeleine/demo/DemoApplication.kt
```

1. Tap "Add to cart", tap "Open detail" right after it, and wait 10 seconds. Check that the detail screen stays and that the latest two records of the events query are `add_to_cart` and the `screen_view` of `DetailViewController` (iOS) or `DetailActivity` (Android).
2. Reinstall the demo, tap "Add to cart", and wait. Check that the popup appears after about 5 seconds and that `popup_impression` is recorded.

Stop the relay server with Control + C, and run the following to point the demos back at the delivery server.

```sh
git checkout -- sdk/ios/demo/MadeleineDemo/AppDelegate.swift sdk/android/demo/src/main/kotlin/madeleine/demo/DemoApplication.kt
rm /tmp/madeleine-relay.py
```

### Control group

End the delivery of the popup from step 3, and register a popup that compares the effect with a treatment group of 50% and has a delivery period of 7 days or longer.

Repeat reinstalling the demo and tapping "Add to cart" until you see both of two cases. In one, the popup appears and `popup_impression` is recorded. In the other, the screen stays as it is and `popup_holdout` is recorded.

### Operating with adb

Before you operate the Android demo with `adb shell input tap`, check with `adb shell dumpsys window | grep mCurrentFocus` that `madeleine.demo` is in front. When the button of a popup brings Chrome to the front, the taps go to Chrome.

## Running on a real Android device

Run the following at the root of the repository to point the demo at the IP address of the Mac and to allow plain HTTP to that address.

```sh
IP=$(ipconfig getifaddr en0)
sed -i '' "s#http://10.0.2.2:8080#http://$IP:8080#" sdk/android/demo/src/main/kotlin/madeleine/demo/DemoApplication.kt
sed -i '' "s#<domain includeSubdomains=\"false\">10.0.2.2</domain>#&<domain includeSubdomains=\"false\">$IP</domain>#" sdk/android/demo/src/main/res/xml/network_security_config.xml
```

1. In the firewall of the Mac, allow incoming connections to the delivery server.
2. Connect the device to the same Wi-Fi network as the Mac. In Chrome on the device, open `http://<IP address of the Mac>:8080/madeleine/app/v1/events`, and check that it returns 405. The URL accepts only POST, so the 405 to the GET of Chrome shows that the request reached the delivery server.
3. Turn on USB debugging on the device, connect it to the Mac, and run the demo module on the device from Android Studio. At launch, allow the access to devices on the local network.
4. After the checks, run `git checkout -- sdk/android/demo` to undo the changes to the address and to plain HTTP.

## When the events stop

When the events stop being recorded, narrow down where the connection stops, from the outside in the following order. On a real device, read `10.0.2.2` as the IP address of the Mac.

1. In Chrome on the emulator, open `http://10.0.2.2:8080/madeleine/app/v1/events`. If it returns anything other than 405, check that the delivery server is running and check the firewall of the Mac.
2. Run `adb shell ping -c 3 10.0.2.2`. If it fails, check the airplane mode and the Wi-Fi of the device.
3. On the Mac, run `sudo tcpdump -i lo0 -n 'tcp dst port 8080 and tcp[tcpflags] & tcp-syn != 0'` (`-i en0` for a real device), tap "Add to cart" in the demo, and wait 2 minutes. The SDK retries at intervals of up to 60 seconds, so a connection attempt shows a SYN within 2 minutes. If a SYN appears, read the log of the delivery server in terminal 1. If no SYN appears, the connection stops inside the device, so go to step 4.
4. Run `adb shell run-as madeleine.demo ls no_backup/madeleine` to list the files of the SDK. If only `events` is there, the SDK has yet to receive a 2xx from the delivery server.

When the connection stops inside the device, do the following two things.

- In the Settings app of the device, allow the demo to access devices on the local network. Android 17 lets an app that targets Android 17 or later connect to addresses on the local network only with this permission.
- Add a `domain` to `network_security_config.xml` that allows plain HTTP to the address that the demo connects to.

## Cleanup

Stop terminal 1 with Control + C, and then run the following at the root of the repository.

```sh
docker compose stop
```
