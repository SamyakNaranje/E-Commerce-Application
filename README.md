# E-Commerce-Application

## Local development on Windows

From the project folder, run `powershell -ExecutionPolicy Bypass -File .\dev.ps1` and open `http://127.0.0.1:8080/`. Saving a view or asset refreshes the open shop and account pages. Saving Go source, module files or `.env` rebuilds and restarts the local server. A compile error leaves the previous build running. Use Ctrl+C to stop or pass `-Port 8081` to use another port.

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
