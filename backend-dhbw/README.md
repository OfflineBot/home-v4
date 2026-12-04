# backend-dhbw

The university: Moodle, the grades from Dualis, the student mailbox and the
timetable, which it writes into the calendar as a feed. It holds the dhbw.app
credentials, and nothing else does.

It is a list of modules in `main.go`; what a module is, and everything about the
account, the database and the session check, is in `backend-core/README.md`.

It does not create an account and does not need `ADMIN_USER`: it reads the users
the private backend writes, out of the same database file, and checks a session or
an n8n token itself.

	go run .      # needs DB_PATH, SESSION_TTL_MINUTES, TOTP_SECRET_KEY, STORAGE_DIR

The proxy sends `/api/moodle`, `/api/grades`, `/api/mail`, `/api/connections`,
`/api/sync`, `/api/calendar/timetable` and the two integration reads here; every
other path goes to the private backend, so neither client knows there are two.
