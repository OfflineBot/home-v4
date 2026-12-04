# backend-core

The part every backend is made of. It owns the account, the database, the session
check, the calendar and the seam a backend is assembled from; it knows no backend
in return, which a test in `module` checks by reading the sources next to it.

## A backend is a list of modules

`main.go` of a backend is `server.Run(name, modules)` and nothing else. One
`module.Module` says what a feature needs:

| Field | What it does |
| --- | --- |
| `Schema` | applied at startup, before any `Setup` |
| `Setup` | runs once the database is open |
| `Routes` | answers under `/api/<Path>`, behind the session check |
| `Integration` | answers under `/api/integration`, behind an n8n token |
| `API` | answers directly under `/api`, for a webhook |
| `Root` | answers outside `/api`: a served page, a git clone, a file link |
| `Public`, `Open` | what needs no session |
| `Streamed` | paths whose body goes to disk instead of memory |
| `Jobs` | background work, on the syncer |
| `OnDeleteUser` | what the database cannot cascade, such as files on disk |

Adding a backend means picking modules and writing a `main.go`. Nothing else is
wired again.

## The database is shared, the code is not

One sqlite file, `DB_PATH`, used by every backend at once: WAL, a busy timeout and
one open connection per process. Each module brings its own schema, so a table
exists wherever its module is mounted. Two backends that both need the account
both mount the core schemas; a table one of them does not know simply is not
there for it.

Reading a table another backend owns is allowed where the overview needs it - the
admin page reads the dhbw connections that way, and tolerates them missing - but
importing that backend's code is not.

## The calendar takes feeds

A backend that brings events declares a feed once:

	calendar.DeclareFeed(calendar.Feed{Source: "timetable", Label: "Uni", Color: "blue"})

and then writes into it with `ReplaceFeedEvents`, reads the user's setting with
`FeedConfig` and clears it with `ClearFeedConfig`. The feed row lives in
`calendar_feeds`, so the backend that only shows the calendar knows the label and
the colour of a feed whose code it does not have. These five calls are the whole
seam a new backend needs.

## One token, two backends

`core/integration` owns the n8n token: the hash lives in `automation_home_access`,
and every backend verifies it against the same table, in its own process, without
asking anyone. A module adds its own paths under `/api/integration` and uses
`integration.User(c)` for the account behind the token.

## Where the parts are

| Folder | What it is |
| --- | --- |
| `backend-core` | account, database, sessions, calendar, syncer, storage, the module seam |
| `backend-private` | the house: lights, machines, files, git, pages, the public store, notifications, automation |
| `backend-dhbw` | the university: Moodle, grades, mail, the timetable feed |
| `backend-libs` | clients for things outside: Dualis, Moodle, EWS, WLED, Shelly, n8n, wake on LAN |

The proxy sends what belongs to the university to `backend-dhbw` and everything
else to `backend-private`, so neither client can tell that there are two.

## Structure inside a module

- the package itself: the logic
- `store`: the sql
- `routes.go`: the router

`store` does not know the logic, the logic does not know the router.

## AI assistance

AI may implement and change the login system: `core/auth`, `core/settings`,
`core/db` including the `*_schema.sql` files, `private/account`, `private/admin`.
Domain logic is written by hand.

Rules that hold there as well: no magic values, not even for testing - config comes
from the environment, everything else is a named constant. No comments in the code.

## Database

sqlite, one file, path from `DB_PATH`. The files in `core/db` are applied in the
order of `schemaFiles` in `core/db/init.go`; everything else comes from the
modules, in the order the backend lists them. A schema file cannot rename a column
that is already there, so a rename is carried over once in a module's `Setup`.

Tables owned by a user carry the user id and `ON DELETE CASCADE`. There is one file
for all users - never one per user.

## Auth

Everything under `/api` needs a session. `server.Run` installs that check for the whole
group before it mounts a single module, so a new route is protected without doing
anything for it. Opting out means naming the exact path in a module's `Public`, or
giving it an `Open` rule when a list cannot say it, such as the public store prefix.
What a module mounts through `Root` lives outside `/api` and outside the check.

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
`frontend/app/lib/password.ts` and in `clientHash` in `backend-core/auth/password.go` -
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

## Public store

One bucket for everyone, not a folder per user: `public_files` is a flat table and the
bytes live under `files/public/<id>`. Reading needs nothing at all - no session, no key -
because the point is a link that works in a browser, in a script and in whatever an
agent is running. `isPublicPath` lets every `/api/public/*` route through except
`/api/public/manage/*`, which is where the account-only parts sit.

Writing needs the key in `public_store.upload_key` unless `uploads_open` is on, which is
the switch for the days where it should take anything at all. A file is capped at 512 MB,
the bucket at 8 GB and 500 files; the upload is streamed, so neither the backend nor the
proxy ever holds it in memory, which is why `/api/public/upload` is exempt from
`bufferBody` the way the private upload is.

| Method and path | Needs | Body or query | Answers |
| --- | --- | --- | --- |
| `GET /api/public/files` | - | - | `200` `{files, usage}` |
| `GET /api/public/files/:id` | - | - | the file, with ranges and an ETag |
| `GET /api/public/files/:id/:name` | - | - | the same, with a readable URL |
| `PUT|POST /api/public/upload` | key | `key`, `name`, `from`, body or `file` part | `201` the file, `401`, `413`, `507` |
| `GET /api/public/manage/settings` | session | - | `200` `{uploads_open, upload_key}` |
| `POST /api/public/manage/settings` | session | `uploads_open` | `200` settings |
| `POST /api/public/manage/settings/key` | session | - | `200` settings, old lines dead |
| `POST /api/public/manage/delete` | session | `id` | `204`, `404` |

	curl -T report.pdf "https://home.example/api/public/upload?key=KEY&name=report.pdf"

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
