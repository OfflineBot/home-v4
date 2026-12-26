package machine

import (
	"bytes"
	"database/sql"
	"errors"
	"io"
	"strings"

	"home-v4/backend/services/db"
	store "home-v4/backend/store/domain_page"

	"golang.org/x/crypto/ssh"
)

// The login shell may be anything (fish, nushell, ...), so the command runs
// in sh. root powers off directly; anyone else goes through sudo, which reads
// the same password from stdin and prints no prompt.
const shutdownCommand = `sh -c 'if [ "$(id -u)" = 0 ]; then exec systemctl poweroff --check-inhibitors=no; fi; ` +
	`exec sudo -S -p "" systemctl poweroff --check-inhibitors=no'`

const maxShutdownOutput = 400

var (
	ErrSudoPassword    = errors.New("sudo rejected the password")
	ErrShutdownRefused = errors.New("shutdown refused")
)

// ShutdownError carries what the machine printed when powering off failed
// for a reason other than sudo.
type ShutdownError struct {
	Detail string
}

func (e *ShutdownError) Error() string {
	return "shutdown failed: " + e.Detail
}

// Shutdown logs in with the password and powers the machine off. The SSH
// password doubles as the sudo password.
func Shutdown(userID, machineID int64, password string) error {
	if password == "" {
		return ErrAuthFailed
	}

	m, err := byID(userID, machineID)
	if err != nil {
		return err
	}

	known, err := store.HostKeyByMachine(db.DB, userID, machineID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if !acquire(userID) {
		return ErrBusy
	}
	defer release(userID)

	client, err := dialSSH(userID, m, known, password, &SessionList{})
	if err != nil {
		return err
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return err
	}
	defer session.Close()

	var output bytes.Buffer
	session.Stdin = strings.NewReader(password + "\n")
	session.Stdout = &output
	session.Stderr = &output
	err = session.Run(shutdownCommand)

	// a machine going down often drops the connection before the command
	// can report back, which is what success looks like here
	var missing *ssh.ExitMissingError
	if err == nil || errors.As(err, &missing) || errors.Is(err, io.EOF) {
		return nil
	}

	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return shutdownFailure(output.String())
	}
	return listFailure(err)
}

func shutdownFailure(output string) error {
	lower := strings.ToLower(output)
	switch {
	case strings.Contains(lower, "incorrect password"),
		strings.Contains(lower, "sorry, try again"),
		strings.Contains(lower, "authentication failure"),
		strings.Contains(lower, "a password is required"):
		return ErrSudoPassword
	case strings.Contains(lower, "not in the sudoers"),
		strings.Contains(lower, "is not allowed to"),
		strings.Contains(lower, "may not run sudo"):
		return ErrShutdownRefused
	}

	detail := strings.TrimSpace(output)
	if len(detail) > maxShutdownOutput {
		detail = detail[:maxShutdownOutput]
	}
	if detail == "" {
		detail = "the shutdown command failed"
	}
	return &ShutdownError{Detail: detail}
}
