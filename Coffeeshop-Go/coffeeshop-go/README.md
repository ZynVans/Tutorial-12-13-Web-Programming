# Coffee Shop (Go)

The PHP Coffeeshop ported to Go, using the Session 12 (relational DB, login, roles)
and Session 13 (JSON API, CSRF, rate limiting, hardening) tutorials.

## Run

1. Start MySQL/MariaDB in XAMPP.
2. phpMyAdmin > SQL tab: run `setup.sql` on your existing `Coffeeshop1` database
   (keeps your products and users). New database instead? Run `schema_fresh.sql`.
3. Needs Go 1.22+. In this folder:
   ```
   go mod tidy
   go run ./cmd/seedadmin     (only if you have no admin yet; admin / admin123; then delete cmd/)
   go run .
   ```
4. Open http://localhost:8080
   Another DB login: set `DB_DSN` (default `root:@tcp(127.0.0.1:3306)/Coffeeshop1?charset=utf8mb4`).

Existing PHP accounts keep working: bcrypt accepts PHP's `password_hash` hashes.

## Who can do what

| Role | Menu | Order | Add/Edit product | Delete product | Users page |
|---|---|---|---|---|---|
| guest | yes | yes | no | no | no |
| customer | yes (10% off) | yes | no | no | no |
| staff | yes | no | yes | no | no |
| admin | yes | no | yes | yes | yes |

## What changed from the PHP version

| Tutorial topic | In this project |
|---|---|
| FOREIGN KEY + JOIN + dropdown | new `categories` table, `product.category_id`, JOIN on the menu, category dropdown in the form |
| Placeholders | every query uses `?` |
| bcrypt + sessions | server-side sessions, new token on every login, HttpOnly cookie |
| Middleware + roles | `withSession` (guests), `requireLogin`, `requireStaff`, `requireAdmin` |
| MySQL error codes | 1062 = "Username is already taken", 1452 = "That category does not exist" |
| JSON API | see below |
| CSRF token | every POST needs `csrf` (form) or `X-CSRF-Token` (API) |
| POST-only mutations | `delete`, `logout` and **ordering** are POST now (PHP used `?order_id=` and `delete.php?id=`) |
| Rate limiting | 5 wrong logins/min/IP gives 429 + Retry-After; registration limited to 10/min/IP |
| Session expiry | 30 minutes idle, cleanup goroutine; guest sessions capped at 5000 |
| Headers, body limit, timeouts | `security.go`, `http.Server` in `main.go`; `SECURE_COOKIES=1` behind HTTPS |

Bugs fixed on the way: `create.php` had no admin check (anyone could add products);
the order list was changed by a GET link; passwords of any length were accepted (now 6 to 72 bytes).

Beyond the tutorial: no `'unsafe-inline'` in the CSP (JS and CSS are in `static/`),
`img-src https:` so product images from other sites still load, logout is a POST form
(the tutorial's homework gap), and a guest's cart survives login.

## JSON API

| Request | Who | Success | Errors |
|---|---|---|---|
| POST /api/login | public | 200 (+ `csrf_token`) | 400, 401, 429 |
| GET /api/me, POST /api/logout | logged in | 200 / 204 | 401 |
| GET /api/categories, /api/products, /api/products/{id} | public | 200 | 400, 404 |
| POST /api/products | staff, admin | 201 | 400, 403, 413, 422 |
| PUT /api/products/{id} | staff, admin | 200 | 400, 403, 404, 422 |
| DELETE /api/products/{id} | admin | 204 | 403, 404 |

Demo page for staff/admin: http://localhost:8080/api-demo

```
curl -i -c c.txt -d "{\"username\":\"admin\",\"password\":\"admin123\"}" http://localhost:8080/api/login
curl -i -b c.txt -H "X-CSRF-Token: TOKEN" -d "{\"name\":\"Mocha\",\"price\":27000,\"url_image\":\"https://example.com/a.jpg\",\"category_id\":1}" http://localhost:8080/api/products
```

## Tests

`go test -race ./...` runs checks that need no database (guards, CSRF, limiter, expiry, templates, validation).

Known gaps (same as the tutorial): the login and register forms have no CSRF token,
and sessions/rate-limit counters live in memory, so a restart logs everyone out.
