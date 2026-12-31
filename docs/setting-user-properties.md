# Setting user properties by user ID

Set the attributes that are decided outside the website and the apps, such as a membership rank that a batch job calculates, by specifying user IDs. The delivery server uses the values for the users who are logged in with those user IDs. When an SDK also sets the same user property, the value set later remains.

The names and the values follow the same rules in the SDKs, in requests and in CSV files:

- A name starts with a letter and has up to 40 letters, digits and underscores. The delivery server accepts up to 25 names.
- A value is a string of up to 100 characters, a number or a time.

By user ID, the user ID also has a limit of 256 characters.

## From your servers

Create an API key and its SHA-256 hash:

```sh
API_KEY=$(openssl rand -hex 32)
echo "API key: $API_KEY"
printf %s "$API_KEY" | openssl dgst -sha256 -r
```

Set the 64 hexadecimal digits of the hash in [`API_KEY_HASHES`](running-the-delivery-server.md#configuration) of the delivery server, and keep the API key on the servers that send the requests. Do not put the API key in the website or the apps, because anyone who has it can change the user properties of every user.

Send the values over HTTPS to `/madeleine/v1/user-properties` under the origin of your website. One request can have up to 1,000 users. A time is an object whose `time` is in the format of RFC 3339 with a UTC offset. `null` clears a value.

```sh
curl https://www.example.com/madeleine/v1/user-properties \
  -H "Authorization: Bearer $API_KEY" \
  -d '{
    "users": [
      {"user_id": "u-1001", "properties": {"rank": "gold", "points": 1200, "registered_at": {"time": "2026-12-01T09:00:00+09:00"}}},
      {"user_id": "u-2002", "properties": {"rank": "silver", "coupon": null}}
    ]
  }'
```

The delivery server returns 204 when it stored all the values. If a part of the request breaks the rules, it stores nothing and returns 400 with the invalid parts:

```json
{"errors":[{"path":"users[1].properties.rank","reason":"the string is longer than 100 characters"}]}
```

To replace an API key, add the hash of the new one to `API_KEY_HASHES`, change the API key on your servers, and then remove the old hash. The delivery server reads `API_KEY_HASHES` when it starts.

## From a CSV file

Open the import page from the operator pages and upload a CSV file in UTF-8 of up to 100 MB. The first row has the names of the columns, and the first column has the user IDs.

```csv
user_id,rank,points
u-1001,gold,1200
u-2002,silver,300
```

A cell with only an integer or a decimal is a number. A time in the format of RFC 3339 with a UTC offset, such as 2026-12-01T09:00:00+09:00, is a time. Any other cell is a string. An empty cell does not change the value. The page shows the number of imported rows, and the lines that were not imported with the reasons.
