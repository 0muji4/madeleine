# Running the delivery server

The delivery server is one program that stores its data in PostgreSQL. Build it at the root of the repository:

```sh
go build -o bin/ ./cmd/madeleine-server
```

Set the environment variables in [Configuration](#configuration), and start it with `./bin/madeleine-server`. The delivery server applies its database migrations at startup.

## Forwarding the requests of the SDKs

Each SDK sends events to the delivery server under the origin of your website. Configure the website's load balancer to forward requests under `/madeleine/` to port 8080 of the delivery server.

## Setting up the operator pages

Prepare a host name only for the operator pages, such as admin.example.com, and set its origin in `OPERATOR_ORIGIN`. Do not use the host of the website, because the scripts on the website could then read the operator pages. Configure a load balancer as follows:

- Forward the requests for the host name to port 8081 of the delivery server, over HTTPS up to the load balancer.
- Keep the Host header unchanged. The delivery server rejects requests to other hosts.
- Send health checks to `/healthz` on port 8080, because health checks usually have another Host header.

Engineers add and stop operators on the host of the delivery server, with `DATABASE_URL` and `OPERATOR_ORIGIN` set as for the delivery server:

```sh
./bin/madeleine-server operator add "Hanako Tanaka"
./bin/madeleine-server operator reissue-url "Hanako Tanaka"
./bin/madeleine-server operator stop "Hanako Tanaka"
```

- `add` adds an operator and prints a URL for registering the first passkey. The URL works once and for 24 hours. Anyone who has it can register a passkey, so send it only to the operator.
- `reissue-url` prints a new URL, for example for an operator who lost every device with a passkey. The previous URL stops working, and the registered passkeys remain.
- `stop` deletes the operator with the passkeys and sessions. The next request of the operator gets the login page. To make the passkey of a lost device unusable, stop the operator and add the operator again.

An operator logs in again 24 hours after the last login. To log in on another device, an operator can add a passkey from the operator pages on that device, or scan the QR code that the browser shows with a phone that has a passkey.

## Configuration

The delivery server reads its configuration from environment variables. It receives events on port 8080.

| Variable | Description | Default |
| --- | --- | --- |
| `DATABASE_URL` | The PostgreSQL connection URL. Its `pool_max_conns` parameter (for example `?pool_max_conns=10`) sets the maximum number of connections. | |
| `WEBSITE_ORIGIN` | The origin of the website, for example `https://www.example.com`. The delivery server accepts events from the website's SDK only from requests whose Origin header matches it. The apps' SDKs send to another path without this check. The preview of a popup opens button URLs that are paths on this origin. Required. | |
| `OPERATOR_ORIGIN` | The origin of the operator pages, for example `https://admin.example.com`. The `operator` command also reads it. Required. | |
| `OPERATOR_ADDR` | The address on which the delivery server listens for the operator pages. | `:8081` |
| `TZ` | The time zone of the dates and times on the operator pages, for example `Asia/Tokyo`. | The system time zone |
| `API_KEY_HASHES` | The SHA-256 hashes, in hexadecimal and separated by commas, of the API keys with which your servers set user properties by user ID. Without it, the delivery server rejects these requests. | |
| `EXPORT_BUCKET` | The bucket of Amazon S3 or of S3-compatible object storage to which the delivery server exports the events of each finished month as Parquet files, one per day, such as events/year=2027/month=01/day=05.parquet. It exports a month 4 days after the month ends, and drops the month from PostgreSQL 2 months after the month ends. The results page of a popup reads the dropped months from these files, so the delivery server needs permission to write and read them. It reads the region and the credentials in the standard ways of AWS, such as `AWS_REGION` and the IAM role of the task. Without it, the delivery server keeps every month in PostgreSQL. | |
| `EXPORT_ENDPOINT` | The URL of S3-compatible object storage other than Amazon S3. The delivery server then uses path-style URLs and sends checksums only when the storage requires them. | |
| `COUNTRY_DATABASE` | The path of an MMDB file that maps IP addresses to countries, such as MaxMind GeoLite2 Country, IPinfo Lite or DB-IP Lite. Obtain it under the terms of its distributor. The delivery server checks every hour whether the file changed and loads it again, so update it by replacing the file. Without it, popups with countries are shown to no user. | |
| `TRUSTED_PROXIES` | The number of proxies in front of the delivery server, such as 1 for an Application Load Balancer and 2 for CloudFront and an Application Load Balancer. The delivery server takes the user's IP address at this position from the right of X-Forwarded-For. With 0, it uses the address that connected to it. | `0` |
| `READ_TIMEOUT`, `WRITE_TIMEOUT` | The timeouts for reading a request and writing a response. They do not limit the requests of operators who have logged in, because uploading a large CSV file can take longer. | `10s` |
| `IDLE_TIMEOUT` | The time before an idle connection is closed. Make it longer than the idle timeout of the load balancer in front of the delivery server. | `75s` |
| `LOG_LEVEL` | `DEBUG`, `INFO`, `WARN` or `ERROR`. With `DEBUG`, the delivery server logs the time it took to handle each event request. | `INFO` |
