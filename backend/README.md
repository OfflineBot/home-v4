
# Backend

## Structure

The backend is split into 3 parts:
- `routes`: the full router
- `services`: the logic for the router
- `store`: the sql queries for the services

There are no plans on adding any more than the main 3 folders!
Only subfolders - each for one domain - are added!


Each domain has code for only its domain!

`store` does not know about `services`; `services` does not know about `routes`

## API

everything is listed under `/api/*`

to see what to use implement swagger later :)


## AI assistance

AI may implement and change the login system:
- `services/auth`, `store/auth`, `routes/auth.go`, `routes/admin.go`
- `services/settings`, `store/settings`
- the database setup in `services/db`, including the `*_schema.sql` files

`routes/domain_page/*` is off limits - domain logic is written by hand!

Two factor auth (TOTP) lives in `services/auth/2factor.go`, no extra dependency.

Rules that hold there as well: no magic values, not even for testing - config comes
from the environment, everything else is a named constant. No comments in the code.

## Database

sqlite, one file, path from `DB_PATH`. The `*_schema.sql` files are applied on startup
in the order listed in `schemaFiles` in `services/db/init.go` - a new schema file has to
be added there, after the files it depends on.

Tables owned by a user carry `owner_id` and `ON DELETE CASCADE`. There is one file for
all users - never one per user.

## Auth

Everything under `/api` needs a session. `CollectRoutes` installs that check for the
whole group before it registers anything, so a new domain route is protected without
doing anything for it. Opting out means putting the exact path into `publicPaths` in
`routes/routes.go` (health, login, register, the notify hook, explore and the app
version) or, for a prefix, into `isPublicPath`. Routes
registered in `main.go` before `CollectRoutes` are not covered by it.

Domain handlers read the logged in user with:

	user := fiber.Locals[*auth.User](c, auth.ContextKey)

Anyone can register, nobody can sign in until an admin approves: `POST /api/auth/register`
is public and leaves `users.approved_at` at NULL, login answers `403` with
`{"not_approved": true}` until `POST /api/auth/approve` with `{"name": "..."}` runs.
`GET /api/auth/pending` lists who is waiting; both need an admin. The approval is checked
after bcrypt, so a wrong password still answers `401` and does not reveal the state.

Passwords are hashed twice. The browser derives
`pbkdf2-sha256(password, "home-v4:" + name, 600000, 32)` and sends it as hex in the
`passwordHash` field; the server runs bcrypt on top of that. The name is trimmed and
lowercased before it goes into the salt, and `users.name` is `COLLATE NOCASE`, so
two spellings that differ only in case are one account. The derivation lives in
`frontend/app/lib/password.ts` and in `clientHash` in `services/auth/password.go` -
both have to stay identical, and a user cannot be renamed without invalidating their
password. Go, WebCrypto and python hashlib were cross checked against each other.

The 8 character minimum is checked in the browser and on `ADMIN_PASSWORD`. The server
only sees the client hash, so it checks that shape instead.

TOTP secrets are encrypted with AES-GCM using `TOTP_SECRET_KEY`. Enabling or disabling
two factor needs the password, not just a session. There are no backup codes - recovery
is `sqlite3 <db> "DELETE FROM user_twofactor WHERE user_id = ?"`.

Failed logins are counted per account in `user_lockouts`, so a lockout survives a
restart. Every 10 failures raise the level: 1 minute, then 2, then 10, then permanent.
A permanent lock answers `423` and also drops that user's sessions; only an admin can
clear it with `POST /api/auth/unlock` and `{"name": "..."}`. A successful login clears
the counter and the level. A temporary lock answers `429`.

`/api/auth/*` also has a per IP rate limit, which only helps once the real client IP is
forwarded - every request currently arrives from the frontend container.

### Endpoints

| Method and path | Needs | Body | Answers |
| --- | --- | --- | --- |
| `GET /api/health` | - | - | `200` |
| `POST /api/auth/register` | - | `name`, `passwordHash` | `201`, `409` taken, `400` not hashed |
| `POST /api/auth/login` | - | `name`, `passwordHash`, `code` | `200` `{token, expires_at}`, `401`, `403` not approved, `423` locked, `429` throttled |
| `POST /api/auth/logout` | session | - | `204` |
| `GET /api/auth/me` | session | - | `200` `{name, is_admin, two_factor}` |
| `POST /api/auth/password` | session | `passwordHash`, `newPasswordHash` | `204`, `401`, `400` |
| `POST /api/auth/2factor/setup` | session | `passwordHash` | `200` `{secret, uri}`, `401`, `409` already on |
| `POST /api/auth/2factor/confirm` | session | `code` | `204`, `401`, `404`, `409` |
| `POST /api/auth/2factor/disable` | session | `passwordHash`, `code` | `204`, `401`, `404` |
| `GET /api/admin/users` | admin | - | `200` `{users: [...]}` |
| `POST /api/admin/users/approve` | admin | `name` | `204`, `404`, `409` already approved |
| `POST /api/admin/users/revoke` | admin | `name` | `204`, `404`, `409`, `403` self |
| `POST /api/admin/users/unlock` | admin | `name` | `204`, `404` |
| `POST /api/admin/users/role` | admin | `name`, `is_admin` | `204`, `404`, `409`, `403` self |
| `POST /api/admin/users/2factor/reset` | admin | `name` | `204`, `404`, `403` self |
| `POST /api/admin/users/delete` | admin | `name` | `204`, `404`, `403` self |

`/api/auth/*` is what a user does to their own account, `/api/admin/*` is what an admin
does to someone else's. Every `/api/admin/users/*` call refuses to target the caller's
own account with `403`: an admin cannot revoke, demote, delete or reset the two factor of
themselves, because each of those is either a way to lock the last admin out or a way to
drop two factor without knowing the password. Revoking an approval and deleting a user
also drop that user's sessions, and a user row cascades into its sessions, settings, two
factor and lockout rows.

A user list entry carries `Name`, `IsAdmin`, `Approved`, `TwoFactor`, `Locked` and
`CreatedAt`, so one call drives the whole admin view - including who is waiting for
approval, which replaces a separate pending endpoint.

Resetting the two factor of another account is the recovery path for a lost
authenticator, since there are no backup codes.

A password change drops every session of that user, including the one that made the
request, so the client has to sign in again. Two factor stays as it was. `passwordHash`
and `newPasswordHash` are both client hashes; the salt is the name, so it does not
change when the password does.

## Notifications

One table of messages per user and one open connection per phone. Nothing is pushed
through Google: `GET /api/notifications/stream` is an SSE stream the Android app holds
open from a foreground service, and a message written by anything else is handed to
every stream of that user at once. The stream sends `: ping` every 25 seconds, so a
client that sees nothing for longer knows the line is dead and reconnects. A phone that
was offline catches up over `/api/notifications/list`, which is why every message is
stored, capped at the newest 200 per user.

Three things write a notification:

- n8n, with `POST /api/integration/notify` and the automation token it already has.
  The `Home: Notification` node fills `title`, `body` and `link` from the workflow, so
  the text is written in n8n, not here.
- Any script, with `GET|POST /api/notify-me`. This is the only route outside
  `/api/health` and `/api/auth/*` that has no session and no credential either: the
  account name picks the recipient and `notify_settings.hook_enabled` is the whole of
  the access control, deliberately, so the line can be pasted into anything. Switched
  off it answers `404`, exactly like an unknown name, and the route is rate limited to
  60 a minute per IP and name. `notify_settings.hook_key` still works in place of the
  name for URLs handed out earlier, and is checked against `user` when both are given.
- The app itself, with `POST /api/notifications/test`.

| Method and path | Needs | Body or query | Answers |
| --- | --- | --- | --- |
| `GET /api/notifications/list` | session | `limit` | `200` `{notifications, unread}` |
| `GET /api/notifications/stream` | session | - | `200` `text/event-stream` |
| `POST /api/notifications/read` | session | `id` | `204` |
| `POST /api/notifications/read-all` | session | - | `204` |
| `POST /api/notifications/delete` | session | `id` | `204` |
| `POST /api/notifications/clear` | session | - | `204` |
| `GET /api/notifications/settings` | session | - | `200` `{hook_enabled, hook_key}` |
| `POST /api/notifications/settings` | session | `hook_enabled` | `200` settings |
| `POST /api/notifications/settings/key` | session | - | `200` settings, old URLs dead |
| `POST /api/notifications/test` | session | - | `200` the message |
| `POST /api/integration/notify` | n8n token | `title`, `body`, `link` | `200` `{sent, id}` |
| `GET|POST /api/notify-me` | the switch | `user`, `title`, `message`, `link`, optional `key` | `200` `{sent, id}`, `404`, `429` |

	curl "https://home.example/api/notify-me?user=name&title=Backup&message=done"

Titles are cut at 120 characters, bodies at 1000, links at 200, and a message without a
title is `400`.

## Integration

`/api/integration/*` is what n8n talks to, with the token from the home credential
rather than a session. Besides the calendar, machine and light routes it answers
`GET /grades` and `GET /mail/recent` for the two polling triggers: the nodes keep the
state of what they have already seen themselves, so these stay plain reads. A mailbox
that is not connected yet answers an empty list instead of an error, because a trigger
starts polling long before that.

The calendar can also be written: `GET /calendar/categories`, `GET /calendar/events`
(`from`/`to` as `YYYY-MM-DD`, default the next seven days) and `POST /calendar/events`
with `title`, `start`, `end` and `category` or `categories`. A category may be given by
its id or by its name, so a workflow does not need to know ids; only categories the
account may write to count, shared ones included. The "Home: Calendar" node uses them.

Every route checks the same access as the website (see "Access"): without the
feature it answers `403` with `{"error":"feature_disabled","feature":"..."}`, and
`GET /me` lists what the token may use.

## Access

What a user may use besides the calendar and the apps page is up to an admin:
`grades`, `moodle`, `mail`, `machine`, `lights` and `automation`, stored in
`user_features` and set with `POST /api/admin/users/features`
(`{"name":"...","features":["mail"]}`). Admins may use everything.

- The API groups check it with `access.Require`; connection and sync routes that
  name a module use `access.RequireModule`, the integration API `access.RequireID`.
- `/api/nav` reports it, so the sidebar, the settings and the dashboard only show
  what is allowed, and the frontend sends a forbidden page back home.
- In n8n the home nodes of a missing feature are not offered and cannot be saved.
- A new user starts without any feature. Everyone who existed when access was
  introduced got all of them once (`user_features_seeded`), so an update takes
  nothing away.

## Single sign-on (later)

Not built yet, on purpose. The intended way is OpenID Connect with Authelia:

1. Authelia gets a client for home-v4 with the redirect
   `https://home.offlinebot.app/api/auth/sso/callback`.
2. The backend adds `GET /api/auth/sso/start` (redirect with state and PKCE) and the
   callback, which checks the ID token, finds the user by a new `users.sso_subject`
   column (linking an existing account by name once) and then calls
   `startSession` in `services/auth/auth.go`, the same place the password login
   ends. Approval and access stay as they are.
3. The frontend gets a "Sign in with SSO" button on the login page and a route that
   stores the returned token in the session cookie, like the login action does.

Forward auth with a `Remote-User` header would be shorter but trusts a header, which
is only safe while nothing but the proxy can reach the backend.

## Releases

A small store for what is handed out, above all the builds of the phone app.
`GET /api/app/version` reads the newest `*.apk` here, by version number and not by
upload time, so publishing a build is uploading it. The tables keep the names of the
public store they grew out of (`public_files`, `public_store`) and the bytes still live
under `files/public/<id>`, so files uploaded before are still there.

Reading needs nothing at all - no session, no key - so the app can fetch an update
before anyone is logged in; `isPublicPath` lets every `/api/releases/*` route through.
Writing always needs the key in `public_store.upload_key`, so a build script can publish
without a session; the key itself and deleting sit under `/api/admin/releases`, behind
the admin check. A file of a name that is already there replaces it once the new one is
stored. A file is capped at 512 MB, the store at 4 GB and 200 files; the upload is
streamed, which is why `/api/releases/upload` is exempt from `bufferBody`.

| Method and path | Needs | Body or query | Answers |
| --- | --- | --- | --- |
| `GET /api/releases` | - | - | `200` `{files}` |
| `GET /api/releases/files/:id` | - | - | the file, with ranges and an ETag |
| `GET /api/releases/files/:id/:name` | - | - | the same, with a readable URL |
| `PUT\|POST /api/releases/upload` | key | `key`, `name`, body or `file` part | `201` the file, `401`, `413`, `507` |
| `GET /api/admin/releases/key` | admin | - | `200` `{upload_key}` |
| `POST /api/admin/releases/key` | admin | - | `200` `{upload_key}`, the old key is dead |
| `POST /api/admin/releases/delete` | admin | `id` | `204`, `404` |

	curl -T home-v4-1.4.0+7.apk "https://home.example/api/releases/upload?key=KEY&name=home-v4-1.4.0%2B7.apk"

A `+` in the query is read as a space, so the build number goes in as `%2B`, or the name
in the `X-File-Name` header instead.

## Apps and navigation

`app_links` holds the other services of the server that the apps page points to, such as
OpenCloud or Forgejo. An admin keeps the list under `/api/admin/links`; every user reads
it from `GET /api/links`, without the entries marked `admin_only` unless they are an
admin. Only `http` and `https` addresses are taken, so a link never runs script in the
page that shows it.

`GET /api/nav` tells the sidebar what the account has set up, so it only offers pages
that can show something: `grades`, `mail` and `moodle` follow the DHBW passwords that are
stored, `machine` is true once there is a machine and `apps` once there is a link the user
may see. Calendar, automation and lights are always there.

| Method and path | Needs | Body | Answers |
| --- | --- | --- | --- |
| `GET /api/nav` | session | - | `200` `{grades, mail, moodle, machine, apps}` |
| `GET /api/links` | session | - | `200` `{links}` |
| `GET /api/admin/links` | admin | - | `200` `{links, colors}` |
| `POST /api/admin/links/create` | admin | `name`, `url`, `description`, `color`, `admin_only`, `position` | `201` the link, `400`, `409` |
| `POST /api/admin/links/update` | admin | the same and `id` | `200` the link, `400`, `404` |
| `POST /api/admin/links/delete` | admin | `id` | `204`, `404` |

## Calendar sharing

An entry can sit in several categories (`calendar_entry_categories`), and a
category can be shared with other users (`calendar_shares`), each share either
view only or with edit rights.

- The recipient sees a shared category as `s:<owner id>:<category id>`, with
  `shared_by` and `can_edit`. Its `hidden` switch is their own.
- They see every entry in it, but only the categories of that entry they can
  see themselves.
- Marks are per user: the owner's is on the entry, everyone else's is in
  `calendar_entry_marks`. A viewer starts from `important` when the owner marked
  it so, otherwise `normal`.
- With edit rights a user can create entries in the shared category, change its
  entries and take them out of it. Deleting removes only the categories they
  may edit; an entry in no category is gone. Categories they cannot edit stay.
- Deleting a category deletes the entries that are in no other category.
  "Delete" on a shared category leaves it for that user only.
- The DHBW timetable cannot be shared.

| Method | Path | Body |
| --- | --- | --- |
| POST | `/api/calendar/events` | `category_ids` (or `category_id`) |
| POST | `/api/calendar/categories/:id/share` | `{"user":"name","can_edit":false}` |
| POST | `/api/calendar/categories/:id/unshare` | `{"user":"name"}` |

The old single `category_id` column is moved into the link table once on
start.

## Mail

`GET /api/mail/messages` narrows with `unread`, `attachments` and `q`; the filter is SQL
on the synced copy, so it costs nothing at Exchange and works offline of it. `q` matches
subject, sender name and sender address, and escapes `%` and `_` so a search for one is
not a wildcard.

`POST /api/mail/messages/read` with `{id, read}` writes through: EWS first with
`UpdateItem` on `message:IsRead`, the local row only after it took. A failure answers
the mail error and leaves the row alone, because a read state that only exists here
would be a lie the next sync silently corrects.

## Environment

| Variable | Used for |
| --- | --- |
| `PORT` | backend listen port |
| `DB_PATH` | sqlite file |
| `SESSION_TTL_MINUTES` | session lifetime, renewed when half of it is left |
| `ADMIN_USER`, `ADMIN_PASSWORD` | first admin, only applied while no user exists |
| `TOTP_SECRET_KEY` | 32 bytes, base64, encrypts the TOTP secrets |
| `SITE_ADDRESS` | Caddy site address in prod |
| `SESSION_COOKIE_SECURE` | frontend, `true` only behind TLS |

Prod runs behind Caddy, which terminates TLS with `tls internal` - a self signed CA whose
root has to be trusted on each device. With a real domain, drop that line from the
`Caddyfile` and Caddy gets a certificate on its own. Dev stays on plain http, so
`SESSION_COOKIE_SECURE` is `false` there.
