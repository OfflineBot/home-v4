# backend-private

The house: lights, machines and their terminals, files, git, published pages, the
public store, notifications and the automation. It serves the account pages too,
so it is the only backend that creates the first admin.

It is a list of modules in `main.go`; what a module is, and everything about the
account, the database and the session check, is in `backend-core/README.md`.

	go run .      # needs DB_PATH, SESSION_TTL_MINUTES, TOTP_SECRET_KEY,
	              # ADMIN_USER, ADMIN_PASSWORD, STORAGE_DIR, GIT_REPOS_DIR

Its Dockerfile is built from the repository root, because core and libs sit next
to it as their own modules.
