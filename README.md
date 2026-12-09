# E-Commerce-Application

## Local development on Windows

From the project folder, run `powershell -ExecutionPolicy Bypass -File .\dev.ps1` and open `http://127.0.0.1:8080/`. Saving a view or asset refreshes the open shop and account pages. Saving Go source, module files or `.env` rebuilds and restarts the local server. The launcher applies MySQL migrations before replacing the running build. Build or migration errors leave the previous server running. Beauty Hub listens on port 8080. Use Ctrl+C to stop the development server.

For mobile use, stop previous Beauty Hub instances and run `powershell -ExecutionPolicy Bypass -File .\dev.ps1 -Lan`. Open the LAN URL printed for the computer's Wi-Fi adapter from a phone on the same network. Windows Firewall must permit inbound access to the selected port on that network. Both devices use the same live-reloading server. Browser location requires HTTPS on the LAN. Customers can still enter their address without coordinates.

## MySQL 8.0 setup

Use MySQL 8.0.17 or newer within the 8.0 series. To use an existing MySQL instance, create a database named `shop` and give your application user access to it. The migration command needs schema creation and alteration privileges. To start a local MySQL container instead, copy `.env.example` to `.env`, set different application and root passwords, and run `docker compose up -d db`. Match the application password in the DSN to `MYSQL_PASSWORD`.

The app loads `.env` from its working directory on startup. Existing shell variables take precedence. To configure the same settings directly in PowerShell, use the following example.

```powershell
$env:MYSQL_DSN = 'shop:YOUR_PASSWORD@tcp(127.0.0.1:3306)/shop'
$env:JWT_SECRET = 'YOUR_RANDOM_SECRET_OF_AT_LEAST_32_BYTES'
$env:COOKIE_SECURE = 'false'
go run . -migrate
go run .
```

For a remote MySQL server with a trusted certificate, append `?tls=true` to the DSN. For Docker deployments, pass `-migrate` as the app container's command argument to initialize the schema before starting the web server. The migration is safe to rerun against the app's MySQL schema. It creates or updates tables and does not import records from PostgreSQL.

To run integration tests, set `TEST_MYSQL_DSN` to a dedicated MySQL test database and run `go test -p 1 ./...`. The tests write to the configured database.

## Password recovery and payment verification

Set `APP_ORIGIN` to the public HTTPS origin. For email reset links, set `SMTP_ADDRESS` to your SMTP host and STARTTLS submission port, `SMTP_FROM` to the sender email, and `SMTP_USER` and `SMTP_PASSWORD` if authentication is required. For mobile reset links, set `RESET_SMS_URL` and `RESET_SMS_TOKEN`. The HTTPS relay receives a bearer-authenticated JSON POST with `to` (an Indian mobile number in international format) and `message`. Reset links expire after 20 minutes.

UPI checkout uses `UPI_ID` and `UPI_PAYEE_NAME`. Unsubmitted UPI reservations expire after 30 minutes. Staff can verify submitted references from Admin Payments. For automatic verification, connect a trusted payment provider that can associate a verified transfer with a Beauty Hub order. Configure a shared `UPI_WEBHOOK_SECRET` of at least 32 bytes and have the provider POST to `/api/payment-events/upi`. Send an integer Unix timestamp in `X-BeautyHub-Timestamp` and the hex HMAC-SHA256 of the timestamp, a period, and the exact raw request body in `X-BeautyHub-Signature`. Requests must be within five minutes of server time. The JSON body must include `order_id`, `amount_paise`, `currency` (INR), `status` (paid) and `reference`. The signed body also accepts optional `payer_name`, `payer_upi_id`, `bank_name` and `upi_app` as supplied by the provider. The application saves those details with the transaction reference, verification source and time. Staff may enter available details while manually verifying a payment. The customer screen checks the saved payment status every five seconds while open and shows success only after verification. A static VPA QR does not send settlement callbacks by itself. Late or mismatched payments require staff review.
