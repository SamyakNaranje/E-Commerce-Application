# E-Commerce-Application

## Local development on Windows

From the project folder, run `go run . -dev` and open the URL printed by the launcher. Set `APP_ENV=development` in your local `.env` to enable live reload automatically with `go run .` on Windows. You can also start the same launcher directly using `powershell -ExecutionPolicy Bypass -File .\dev.ps1`. Saving a view or asset refreshes the open shop and account pages. Saving Go source, module files or `.env` rebuilds and restarts the local server. The launcher applies MySQL migrations before replacing the running build. Build or migration errors leave the previous server running. Beauty Hub listens on port 4200. Use Ctrl+C to stop the development server, or run `go run . -no-reload` to start a single server without file watching. Production startup is unaffected.

For mobile use, stop previous Beauty Hub instances and run `powershell -ExecutionPolicy Bypass -File .\dev.ps1 -Lan`. Open the LAN URL printed for the computer's Wi-Fi adapter from a phone on the same network. Windows Firewall must permit inbound access to the selected port on that network. Both devices use the same live-reloading server. Browser location requires HTTPS on the LAN. Customers can still enter their address without coordinates.

### Local HTTPS on port 4200

Generate certificates with `go run ./cmd/localtls`. This creates the ignored `local-tls` directory with a one-year server certificate for localhost, loopback and the PC's current private IPv4 addresses. Configure `.env` with `TLS_CERT_FILE=local-tls/server.pem`, `TLS_KEY_FILE=local-tls/server.key` and `COOKIE_SECURE=true`. Leave `APP_ORIGIN` empty for local access through both localhost and the LAN address. Start the app using the LAN launcher above. The server uses TLS 1.2 or newer on port 4200.

On Windows, install only `local-tls/beauty-hub-local-ca.cer` into the current user's Trusted Root Certification Authorities store. In PowerShell, run `Import-Certificate -FilePath .\local-tls\beauty-hub-local-ca.cer -CertStoreLocation Cert:\CurrentUser\Root`. Copy the same public CA certificate to the phone and install it as a trusted CA through the device's certificate settings. For iOS, enable full trust for the certificate in Certificate Trust Settings. Use the printed LAN HTTPS URL. Keep `server.key` private. If the PC's LAN address changes or the certificate expires, move the old `local-tls` directory aside, generate a new certificate and trust the replacement CA on each device.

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

## Sign-in and production HTTPS

- Administrators sign in with their email and password. Delivery OTP is used only for order handover.
- New and changed passwords require 6 to 15 characters, including an uppercase letter, a lowercase letter, a digit and one of `@ # $ % & !`. Only these letters, digits and symbols are allowed. Existing passwords continue to work at sign-in.
- In production, set `APP_ENV=production`, `COOKIE_SECURE=true`, and `APP_ORIGIN` to the exact public HTTPS origin. Use the Nginx TLS configuration as a starting point, replace the sample domain and certificate paths, and restrict direct access to the Go listener on port 4200. `TRUSTED_PROXIES` defaults to loopback. For a separate proxy or container, set it to the exact proxy source IPs or private proxy network. The proxy must overwrite `X-Forwarded-Proto` with the external connection protocol.

## Delivery OTP

- Customers use a 10-digit phone number for signup, saved addresses, profile edits and checkout. Email-only signup still works.
- Once the order is dispatched, the assigned executive requests its four-digit delivery OTP. The customer gets it by SMS and in the order details. The same code remains valid until handover. Five incorrect attempts pause verification for five minutes.
- The executive verifies the code before collecting cash or handing over the order. After verification, **Complete handover** records delivery and any collected COD payment in one transaction. Prepaid orders require verified payment before handover.
- Apply the MySQL migration before starting the updated app. It creates the delivery handover table.

## Password recovery and payment verification

Set `APP_ORIGIN` to the public HTTPS origin. For email reset links, set `SMTP_ADDRESS` to your SMTP host and STARTTLS submission port, `SMTP_FROM` to the sender email, and `SMTP_USER` and `SMTP_PASSWORD` if authentication is required. For mobile reset links, set `RESET_SMS_URL` and `RESET_SMS_TOKEN`. The HTTPS relay receives a bearer-authenticated JSON POST with `to` (an Indian mobile number in international format) and `message`. Reset links expire after 20 minutes.

### Send guest tracking and delivery SMS from your Android SIM

Install [SMS Gateway for Android](https://docs.sms-gate.app/getting-started/public-cloud-server/), enable Cloud Server, and tap **Start Service**. Copy the gateway username and password from the app, then find your phone's device ID in the [SMSGate dashboard](https://dashboard.sms-gate.app/). Set these values in the project's private `.env` and restart Beauty Hub.

```dotenv
GUEST_SMS_PROVIDER=smsgate
SMSGATE_USERNAME=
SMSGATE_PASSWORD=
SMSGATE_DEVICE_ID=
SMSGATE_SIM_NUMBER=
```

Leave the SIM number blank to use the phone's default SMS SIM, or enter the slot number, such as `1` or `2`. Keep the phone online and the gateway service running. Beauty Hub sends the destination number and code to SMSGate over HTTPS. SMSGate forwards the request to the selected phone, which sends the SMS through its SIM. Your carrier's SMS plan applies.

Guest checkout requires a four-digit order confirmation OTP before either cash or UPI orders can be placed. The code expires after five minutes, allows five attempts, and can be resent after one minute. Verification is tied to the mobile number and checkout attempt for 15 minutes. Apply `go run . -migrate` before starting this version to add the verification fields. The existing SMS gateway configuration is used for checkout confirmation.

The order placement message includes the customer's name and order number. For guest and account customers, Beauty Hub sends and shows the four-digit delivery OTP only after the assigned executive requests it. Guests can also see it in verified order tracking, and signed-in customers can see it in My Orders.

After verified delivery, Beauty Hub sends the same English confirmation by SMS and in the app to both guest and account customers. The SMS uses the order's delivery mobile number.

UPI checkout uses `UPI_ID` and `UPI_PAYEE_NAME`. Unsubmitted UPI reservations expire after 30 minutes. Staff can verify submitted references from Admin Payments. For automatic verification, connect a trusted payment provider that can associate a verified transfer with a Beauty Hub order. Configure a shared `UPI_WEBHOOK_SECRET` of at least 32 bytes and have the provider POST to `/api/payment-events/upi`. Send an integer Unix timestamp in `X-BeautyHub-Timestamp` and the hex HMAC-SHA256 of the timestamp, a period, and the exact raw request body in `X-BeautyHub-Signature`. Requests must be within five minutes of server time. The JSON body must include `order_id`, `amount_paise`, `currency` (INR), `status` (paid) and `reference`. The signed body also accepts optional `payer_name`, `payer_upi_id`, `bank_name` and `upi_app` as supplied by the provider. The application saves those details with the transaction reference, verification source and time. Staff may enter available details while manually verifying a payment. The customer screen checks the saved payment status every five seconds while open and shows success only after verification. A static VPA QR does not send settlement callbacks by itself. Late or mismatched payments require staff review.

### Razorpay UPI gateway

Set `RAZORPAY_KEY_ID` and `RAZORPAY_KEY_SECRET` in the private `.env` using your Razorpay Dashboard credentials. The existing UPI option automatically uses Razorpay Standard Checkout for new orders when both keys are configured. Previously created manual UPI orders retain their original payment flow. Apply `go run . -migrate` before running the updated application.

Enable automatic capture in the Razorpay Dashboard. Razorpay payments are marked paid only after the server verifies the provider order, payment, amount, INR currency and capture status. Configure a public HTTPS webhook endpoint at `/api/payment-events/razorpay`, subscribe to `payment.captured`, and set its signing secret as `RAZORPAY_WEBHOOK_SECRET`. Localhost cannot receive public webhooks. Checkout signature verification and the status action can still retrieve the payment from Razorpay directly. A newly verified capture on an expired or cancelled Razorpay checkout queues a full refund. The worker reuses the same idempotency key on network retries and tracks pending refunds by ID. Review failed refunds in Admin Payments. See the [Razorpay Standard Checkout documentation](https://razorpay.com/docs/payments/payment-gateway/web-integration/standard/integration-steps/) for account setup.

New UPI checkouts reserve stock and persist the payment attempt with the checkout details. Only verified, captured payment promotes the reservation to a placed order, records its placement time, sends placement confirmation, and makes it visible in Admin Orders. An expired or cancelled checkout releases its inventory; Admin Payments shows the refund status and Razorpay refund ID for late captures. Retrying a checkout with the same key resumes the original payment method. Run the database migration before starting this version.

New Razorpay UPI checkouts automatically open Standard Checkout, which presents a dynamic UPI QR on desktop and the supported UPI app flow on mobile. The checkout checks for captured payments in the background and displays the success receipt only after server verification. Admin Orders and Payments display the Razorpay order ID, payment ID, amount, bank reference when available, and verification time together with the order details.
