package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneUsersSettings(t *testing.T) {
	exercise(t, "sqlite:"+filepath.Join(t.TempDir(), "db.sqlite"))
}

// TestLiveDatabases runs the same checks on real servers named by
// MOCKPIT_TEST_MYSQL, MOCKPIT_TEST_POSTGRES and MOCKPIT_TEST_MONGO (CI)
func TestLiveDatabases(t *testing.T) {
	for _, env := range []string{"MOCKPIT_TEST_MYSQL", "MOCKPIT_TEST_POSTGRES", "MOCKPIT_TEST_MONGO"} {
		t.Run(env, func(t *testing.T) {
			dsn := os.Getenv(env)
			if dsn == "" {
				t.Skip(env + " not set")
			}
			exercise(t, dsn)
		})
	}
}

func exercise(t *testing.T, dsn string) {
	s, err := Open(dsn, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_ = s.Clear()
	for _, u := range []string{"ada"} {
		_ = s.DeleteUser(u)
	}
	old := time.Now().Add(-48 * time.Hour)
	for i := range 7 {
		ts := time.Now()
		if i < 5 {
			ts = old
		}
		if err := s.Add(&Entry{Time: ts, Method: "GET", Path: "/x"}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := s.Prune(time.Now().Add(-24 * time.Hour)); err != nil || n != 5 {
		t.Fatalf("pruned %d, %v", n, err)
	}
	if l, _ := s.List(Filter{}); len(l) != 2 {
		t.Fatalf("left %d", len(l))
	}
	if err := s.Add(&Entry{Time: time.Now(), Method: "POST", Path: "/100%_done", Query: "a=1", Status: 404, ReqBody: []byte{0xff}, ReqSize: 1}); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(Filter{Path: "100%_DONE?a", Status: "4xx", Method: "post"}); err != nil || len(l) != 1 {
		t.Fatalf("search: %v %v", l, err)
	} else if e, err := s.Get(l[0].ID); err != nil || e.ReqBase64 == "" {
		t.Fatalf("get: %v %v", e, err)
	}

	if n, _ := s.CountUsers(); n != 0 {
		t.Fatal(n)
	}
	if err := s.CreateUser("ada", "h1"); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateUser("ada", "h2"); err == nil {
		t.Fatal("duplicate user accepted")
	}
	_ = s.CreateSession("k1", "ada", time.Now().Add(time.Hour))
	_ = s.CreateSession("k2", "ada", time.Now().Add(-time.Hour))
	if u, err := s.GetSession("k1"); err != nil || u != "ada" {
		t.Fatal(u, err)
	}
	if _, err := s.GetSession("k2"); err != ErrNotFound {
		t.Fatal("expired session accepted")
	}
	if err := s.DeleteUser("ada"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession("k1"); err != ErrNotFound {
		t.Fatal("session outlived its user")
	}
	_ = s.SetSetting("docs.password", "a")
	_ = s.SetSetting("docs.password", "b")
	if v, _ := s.Setting("docs.password"); v != "b" {
		t.Fatal(v)
	}
	if Redact("postgres://u:secret@h/db") != "postgres://u:***@h/db" {
		t.Fatal(Redact("postgres://u:secret@h/db"))
	}
}
