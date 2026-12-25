package machine

import (
	"database/sql"
	"errors"
	"io"
	"strings"

	"home-v4/backend/services/db"
	store "home-v4/backend/store/domain_page"

	"golang.org/x/crypto/ssh"
)

// root powers off directly; anyone else goes through sudo, which reads the
// same password from stdin and prints no prompt
const shutdownCommand = `if [ "$(id -u)" = 0 ]; then systemctl poweroff; else sudo -S -p '' systemctl poweroff; fi`

var ErrShutdownRefused = errors.New("shutdown refused")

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

	session.Stdin = strings.NewReader(password + "\n")
	err = session.Run(shutdownCommand)

	// a machine going down often drops the connection before the command
	// can report back, which is what success looks like here
	var missing *ssh.ExitMissingError
	if err == nil || errors.As(err, &missing) || errors.Is(err, io.EOF) {
		return nil
	}

	var exit *ssh.ExitError
	if errors.As(err, &exit) {
		return ErrShutdownRefused
	}
	return listFailure(err)
}
