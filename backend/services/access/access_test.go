package access

import (
	"path/filepath"
	"slices"
	"testing"

	"home-v4/backend/services/auth"
	"home-v4/backend/services/db"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "home.db"))
	db.AddSchema("access/schema.sql", Schema)
	if err := db.Setup(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.DB.Close() })
}

func addUser(t *testing.T, name string, admin bool) int64 {
	t.Helper()
	result, err := db.DB.Exec("INSERT INTO users (name, password_hash, is_admin) VALUES (?, 'x', ?)", name, admin)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := result.LastInsertId()
	return id
}

func TestSeedGrantsExistingUsersOnce(t *testing.T) {
	setup(t)
	old := addUser(t, "old", false)

	if err := Seed(); err != nil {
		t.Fatal(err)
	}
	fresh := addUser(t, "fresh", false)
	if err := Seed(); err != nil {
		t.Fatal(err)
	}

	if got, _ := Granted(old); !slices.Equal(got, Features) {
		t.Errorf("existing user got %v, want all", got)
	}
	if got, _ := Granted(fresh); len(got) != 0 {
		t.Errorf("new user got %v, want none", got)
	}
}

func TestAllowed(t *testing.T) {
	setup(t)
	if err := Seed(); err != nil {
		t.Fatal(err)
	}
	userID := addUser(t, "bob", false)
	adminID := addUser(t, "boss", true)

	if err := Set(userID, []string{Mail, Lights}); err != nil {
		t.Fatal(err)
	}
	if err := Set(userID, []string{"files"}); err != ErrUnknownFeature {
		t.Errorf("unknown feature: %v", err)
	}

	user := &auth.User{ID: userID}
	admin := &auth.User{ID: adminID, IsAdmin: true}

	cases := []struct {
		user    *auth.User
		feature string
		want    bool
	}{
		{user, Mail, true},
		{user, Lights, true},
		{user, Moodle, false},
		{user, "calendar", true},
		{admin, Moodle, true},
		{nil, Mail, false},
	}
	for _, c := range cases {
		if got, err := Allowed(c.user, c.feature); err != nil || got != c.want {
			t.Errorf("Allowed(%v, %s) = %v, %v; want %v", c.user, c.feature, got, err, c.want)
		}
	}

	if ok, _ := AllowedID(userID, Machine); ok {
		t.Error("AllowedID gave machine to bob")
	}
	if ok, _ := AllowedID(adminID, Machine); !ok {
		t.Error("AllowedID refused the admin")
	}
	if got, _ := Of(admin); !slices.Equal(got, Features) {
		t.Errorf("Of(admin) = %v", got)
	}
}

func TestForModule(t *testing.T) {
	for module, want := range map[string]string{"dualis": Grades, "moodle": Moodle, "mail": Mail, "timetable": ""} {
		if got := ForModule(module); got != want {
			t.Errorf("ForModule(%s) = %q, want %q", module, got, want)
		}
	}
}
