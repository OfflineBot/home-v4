package machine

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"home-v4/backend/services/db"

	"golang.org/x/crypto/ssh"
)

// fakeSSH accepts the password "pw", records the command and stdin of the
// first exec and answers with the given exit status.
type fakeSSH struct {
	addr    string
	status  uint32
	stderr  string
	command chan string
	stdin   chan string
}

func startFakeSSH(t *testing.T, status uint32) *fakeSSH {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{
		PasswordCallback: func(_ ssh.ConnMetadata, password []byte) (*ssh.Permissions, error) {
			if string(password) == "pw" {
				return nil, nil
			}
			return nil, errors.New("no")
		},
	}
	config.AddHostKey(signer)

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })

	f := &fakeSSH{addr: listener.Addr().String(), status: status, command: make(chan string, 1), stdin: make(chan string, 1)}
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go f.serve(conn, config)
		}
	}()
	return f
}

func (f *fakeSSH) serve(conn net.Conn, config *ssh.ServerConfig) {
	_, chans, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		conn.Close()
		return
	}
	go ssh.DiscardRequests(reqs)

	for newChan := range chans {
		channel, requests, err := newChan.Accept()
		if err != nil {
			continue
		}
		go func() {
			for req := range requests {
				if req.Type != "exec" {
					req.Reply(false, nil)
					continue
				}
				length := binary.BigEndian.Uint32(req.Payload)
				f.command <- string(req.Payload[4 : 4+length])
				req.Reply(true, nil)

				buf := make([]byte, 64)
				n, _ := io.ReadAtLeast(channel, buf, 1)
				f.stdin <- string(buf[:n])

				if f.stderr != "" {
					channel.Stderr().Write([]byte(f.stderr))
				}
				status := make([]byte, 4)
				binary.BigEndian.PutUint32(status, f.status)
				channel.SendRequest("exit-status", false, status)
				channel.Close()
			}
		}()
	}
}

func machineFor(t *testing.T, addr string) int64 {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "home.db"))
	db.AddSchema("machine/schema.sql", Schema)
	if err := db.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.DB.Close() })

	if _, err := db.DB.Exec("INSERT INTO users (id, name, password_hash) VALUES (1, 'u', 'x')"); err != nil {
		t.Fatal(err)
	}

	host, port, _ := net.SplitHostPort(addr)
	p, _ := strconv.Atoi(port)
	m, err := Create(1, Machine{
		Name: "pc", MAC: "aa:bb:cc:dd:ee:ff", Username: "me",
		Broadcast: "127.255.255.255", IP: host, SSHPort: uint16(p), WakeOnLanPort: 9,
	})
	if err != nil {
		t.Fatal(err)
	}
	return m.ID
}

func TestShutdownRunsPoweroffWithThePasswordForSudo(t *testing.T) {
	server := startFakeSSH(t, 0)
	id := machineFor(t, server.addr)

	if err := Shutdown(1, id, "wrong"); !errors.Is(err, ErrAuthFailed) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := Shutdown(1, id, "pw"); err != nil {
		t.Fatal(err)
	}
	if got := <-server.command; got != shutdownCommand {
		t.Fatalf("ran %q", got)
	}
	if got := <-server.stdin; got != "pw\n" {
		t.Fatalf("stdin %q", got)
	}
}

func TestShutdownTellsAWrongSudoPasswordApart(t *testing.T) {
	server := startFakeSSH(t, 1)
	server.stderr = "Sorry, try again.\nsudo: 1 incorrect password attempt\n"
	id := machineFor(t, server.addr)

	if err := Shutdown(1, id, "pw"); !errors.Is(err, ErrSudoPassword) {
		t.Fatalf("wrong sudo password: %v", err)
	}
}

func TestShutdownReportsARefusal(t *testing.T) {
	server := startFakeSSH(t, 1)
	server.stderr = "me is not in the sudoers file.\n"
	id := machineFor(t, server.addr)

	if err := Shutdown(1, id, "pw"); !errors.Is(err, ErrShutdownRefused) {
		t.Fatalf("refused sudo: %v", err)
	}
}

func TestShutdownPassesOtherFailuresOn(t *testing.T) {
	server := startFakeSSH(t, 1)
	server.stderr = "Operation inhibited by \"gdm\"\n"
	id := machineFor(t, server.addr)

	var failed *ShutdownError
	if err := Shutdown(1, id, "pw"); !errors.As(err, &failed) || !strings.Contains(failed.Detail, "inhibited") {
		t.Fatalf("other failure: %v", err)
	}
}

func TestShutdownCommandRunsInSh(t *testing.T) {
	if !strings.HasPrefix(shutdownCommand, "sh -c '") || !strings.HasPrefix(tmuxListCommand, "sh -c '") {
		t.Fatal("commands must not depend on the login shell")
	}
}

func TestUpdateChangesTheMachine(t *testing.T) {
	id := machineFor(t, "127.0.0.1:22")

	updated, err := Update(1, id, Machine{
		Name: "desk", MAC: "aa:bb:cc:dd:ee:01", Username: "other",
		Broadcast: "192.168.1.255", IP: "192.168.1.20", SSHPort: 2222, WakeOnLanPort: 7,
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated.Name != "desk" || updated.IP != "192.168.1.20" || updated.SSHPort != 2222 {
		t.Fatalf("not updated: %+v", updated)
	}
	if _, err := Update(1, id+1, *updated); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown machine: %v", err)
	}
	if _, err := Update(1, id, Machine{Name: "x"}); !errors.Is(err, ErrInvalidMachine) {
		t.Fatalf("invalid machine: %v", err)
	}
}
