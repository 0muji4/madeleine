# DD: Setting user properties by user ID

## Background

PRD: Setting user properties by user ID requires two paths. One is the path by which the servers of the website and the app send the names and values of user properties to the delivery server, specifying user IDs (R1). The other is the path by which the marketer uploads a CSV file from the operator pages (R2). In addition, the PRD requires the delivery server to accept requests that specify user IDs only from the servers of the website and the app (N1).

The delivery server currently has two listeners. The public listener accepts events from the SDK and requests for popup images. These requests arrive from users' browsers and devices, so anyone can send a request of the same form. The listener for the operator pages accepts only requests from marketers and engineers who have logged in with passkeys (DD: Operator pages). The upload of R2 is an operation that marketers perform on the operator pages, so the listener for the operator pages can accept it. In contrast, the senders of R1 are not people but servers and batch jobs, which cannot log in with passkeys, because a passkey verifies a person on a device.

The question this DD answers is how the delivery server tells the requests of R1 from the servers of the website and the app apart from other requests, when no person logs in.

## Overview

The delivery server handles user properties that specify user IDs in the following order.

1. The servers of the website and the app send user IDs and the names and values of user properties to the public listener as JSON, with an API key (Q1).
2. The delivery server compares the hash of the received API key with the hashes that the engineer configured. The delivery server writes the values only when one of them matches.
3. The marketer uploads a CSV file on the operator pages. Within the upload request, the delivery server writes the values in batches of a fixed number of values. When it finishes writing, the delivery server shows the rows that it could not import and the reasons.
4. The delivery server writes the values of both paths to the same table as the values from the SDK, as values linked to the user ID. The delivery server treats the time of receipt as the time of setting, and compares it with the time of the value from the SDK to decide which is later.

In this design, the decision with a trade-off between options is the following one.

- Q1: An API key can be used whatever network the sender is on, and requests can be sent with curl alone. In exchange, the sender holds a fixed secret, and if it leaks, a third party can send requests. However, this request only rewrites values and cannot read them, so the damage of a leak is limited to changing which users popups are shown to.

## Q1 How to identify the servers of the website and the app

By N1, the delivery server accepts requests that specify user IDs only from the servers of the website and the app. A request from the SDK changes only the values linked to the visitor ID of that request. In contrast, a request of R1 changes the values of the user IDs that the sender specifies. The sender is a server of the website or the app, or in some cases a batch job that runs in another cloud. Also, each organization runs this product in its own environment, so the load balancer in front of the delivery server and the available authentication infrastructure differ by organization.

### Chosen: an API key

The delivery server accepts the requests of R1 on the public listener, and requires an API key in the request. The servers of the website and the app put the API key in the Authorization header and send the request over HTTPS. The delivery server rejects requests whose API key does not match. Major tools also identify requests from servers by a secret. /users/track of Braze requires an API key with the users.track permission ([Braze](https://www.braze.com/docs/api/endpoints/user_data/post_user_track)). The Measurement Protocol of GA4 requires an api_secret, and its documentation advises using it in trusted environments such as server-to-server communication ([Google](https://developers.google.com/analytics/devguides/collection/protocol/ga4/sending-events)).

With this method, the sender can send requests from any network, with curl alone. In exchange, the sender holds a fixed secret, and if the API key leaks, a third party can also send requests. However, the requests of R1 only rewrite values, and have no function to read them. Therefore, the damage of a leak is limited to a third party changing which users popups are shown to. Since the damage stays within this range, the method of identifying the sender only needs strength that matches this damage. To prepare for a leak, the delivery server accepts several API keys at the same time, so that the engineer can replace an API key without stopping the requests.

### Rejected: identifying by network

Another option is to add a third listener that accepts only the requests of R1 on an internal address, and to restrict the senders with a firewall. With this method, neither the sender nor the delivery server needs to hold a secret.

However, whether N1 is met depends on the network settings of the environment where the delivery server runs. If a wrong setting exposes the listener to the outside, anyone can rewrite the values of any user, which violates N1. Furthermore, a batch job that runs in another cloud may not be able to reach the internal address of the delivery server, and then cannot use the requests of R1.

### Rejected: verifying a signature with a public key

Another option is for the sender to sign requests with a private key, and for the delivery server to verify the signature with the public key. mTLS, which uses client certificates, also identifies the sender with a public key. With this method, the delivery server holds no secret, so requests cannot be forged even if the configuration or a backup of the delivery server leaks.

However, the secret is more likely to leak on the sender's side, from the configuration of a batch job or an analyst's computer. On the sender's side, a private key and an API key are the same in that a leak lets a third party send requests. Protection against a leak on the delivery server's side is also available with an API key, by having the delivery server hold only its hash (Detailed design). On the other hand, with signatures, the sender needs to compute a signature for every request, and can no longer send requests with curl alone. With mTLS, in an environment where TLS terminates at the load balancer in front of the delivery server, the delivery server cannot verify the certificate.

### Rejected: OAuth 2.0 client credentials

Another option is for the sender to get a short-lived access token from an authorization server, and to send requests with that token. With this method, a leaked token can be used only for a short time.

However, the sender holds a client secret to get the token, so a fixed secret remains, as with an API key. Furthermore, each organization would need to provide an authorization server, which does not fit the premise that this product can run in any environment. This method is worth its cost when the damage of a leak is large, for example when the requests read users' data.

## Detailed design

### Request format

The servers of the website and the app POST the following JSON to /madeleine/v1/user-properties on the public listener.

```json
{
  "users": [
    {"user_id": "u-1001", "properties": {"rank": "gold", "points": 1200, "registered_at": {"time": "2026-12-01T09:00:00+09:00"}}},
    {"user_id": "u-2002", "properties": {"rank": "silver", "coupon": null}}
  ]
}
```

JSON distinguishes strings from numbers, so the delivery server receives the type of each value as it is. JSON has no type for times, so the value of a time is an object with the name time, which holds an RFC 3339 time with a UTC offset. A name whose value is null clears that value. Requests from the SDK use Protobuf because this product maintains the SDK code for all platforms. In contrast, the senders of R1 are batch jobs in various languages and curl, so the format is JSON, which every language can handle as standard. One request can contain up to 1,000 users. The bulk version of /users/track of Braze also updates up to 1,000 users in one request ([Braze](https://www.braze.com/docs/api/endpoints/user_data/post_user_track_bulk)). The rules for names and values are the same as for user properties set through the SDK.

The delivery server checks the whole request before writing. If even one user or value breaks the rules, the delivery server writes nothing, and returns the invalid parts and the reasons in the response. The sender can correct those parts and send the same request again. For a valid request, the delivery server writes the values of up to 1,000 users in one transaction.

### How API keys are held

The engineer creates an API key from 32 random bytes, and lists its SHA-256 hash in the configuration of the delivery server. The delivery server accepts a request only when the hash of the received API key matches one of the configured hashes. The delivery server does not hold the API key itself, so even if its configuration leaks, the API key cannot be learned from it. An API key is a random value that cannot be guessed, so a slow hash function like those for passwords is not needed. To replace an API key, the engineer adds the new hash, then changes the API key of the sender, and then deletes the old hash.

### How CSV files are read

The delivery server reads the first row as the name of each column, and treats the first column as the user IDs. How values are read follows the CSV import of Braze. Braze defines a number as an integer or a decimal without spaces or commas, and allows a string to contain commas when it is enclosed in double quotes ([Braze](https://www.braze.com/docs/user_guide/data/unification/user_data/import_users/csv/)). The delivery server also reads a cell in this number format as a number. It reads a cell that is an RFC 3339 time with a UTC offset, such as 2026-12-01T09:00:00+09:00, as a time, and any other cell as a string. For an empty cell, the delivery server does not change the value. Braze also does not overwrite a user's existing value with an empty value. To clear a value, the requests of R1 are used.

The character encoding of the file is UTF-8, and the delivery server skips a BOM at the beginning, because spreadsheet software can add a BOM when it saves a UTF-8 CSV file. The delivery server does not import a row whose user ID or value breaks the rules, and shows the row number and the reason on the operator pages. It imports the other rows.

### Importing large files

The delivery server finishes the import within the upload request. Measured on PostgreSQL 16 in a 2-core environment, writing the values of 1 million users to a table that already had 1 million rows of values took about 10 seconds. The upper limit of the file size is 100 MB. In a file whose user IDs are UUIDs and which has one value per user, a row is about 45 bytes, so 100 MB is about 2.2 million rows. At this size, the marketer waits for the result of the upload for no more than tens of seconds. The time grows with the number of values, not with the size of the file. A file of 15 MB with 25 values per user, which has 4.5 million values, took about 40 seconds, so a file of 100 MB in this form takes several minutes.

The delivery server splits the transactions into batches of about 10,000 values, without splitting a row. A file with one value per user has 10,000 rows in a transaction. This keeps each transaction short, so that the import does not compete with the recording of events for connections to PostgreSQL for a long time. Even if a row in the middle breaks the rules, the rows before and after it are written. Writing the same value again does not change the result, so the marketer can upload the corrected file as it is.

### Where the values are written and the time of setting

The delivery server creates, from the user ID, a user's key in the same form as for the values from the SDK, and writes to the same table as those values. Therefore, the delivery server uses the values of R1 and R2 in checks as the values of the user who is logged in with that user ID.

The delivery server treats the time at which it received the values of R1 and R2 as the time of setting. The values from the SDK have the time at which the website or the app set them. The delivery server compares these two times and keeps the value set later. If the sender specified the time, a value from a batch job with a wrong clock could overwrite a value set later through the SDK. The values of R1 and R2 are set at the moment they are sent, so the time of receipt is sufficient.
