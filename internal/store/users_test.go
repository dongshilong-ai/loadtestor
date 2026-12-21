package store

import (
	"context"
	"reflect"
	"testing"
	"time"
)

func cleanUsers(t *testing.T, db *DB) {
	t.Helper()
	if _, err := db.Pool.Exec(context.Background(), `DELETE FROM worker_users`); err != nil {
		t.Fatalf("clean worker_users: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM worker_users`)
	})
}

func TestWorkerUserCRUD(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	user := WorkerUser{
		ID:           randomUUID(t),
		Name:         "zeta",
		Endpoint:     "host:1234",
		Protocol:     "fix",
		Password:     "secret",
		SenderCompID: "SEND",
		TargetCompID: "TARG",
		Enabled:      true,
		Status:       "AVAILABLE",
	}
	if err := db.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}

	got, err := db.GetUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, user) {
		t.Fatalf("round trip mismatch:\n got %+v\nwant %+v", got, user)
	}

	other := WorkerUser{
		ID: randomUUID(t), Name: "alpha", Endpoint: "host:2", Protocol: "bin",
		Password: "p", Enabled: true, Status: "AVAILABLE",
	}
	if err := db.CreateUser(ctx, other); err != nil {
		t.Fatal(err)
	}
	list, err := db.ListUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("got %d users, want 2: %+v", len(list), list)
	}
	if list[0].Name != "alpha" || list[1].Name != "zeta" {
		t.Fatalf("users not ordered by name: %+v", list)
	}

	user.Name = "renamed"
	user.Password = ""
	if err := db.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "renamed" {
		t.Fatalf("name after update = %q", got.Name)
	}
	if got.Password != "secret" {
		t.Fatalf("blank password update replaced password: %q", got.Password)
	}

	user.Password = "newsecret"
	if err := db.UpdateUser(ctx, user); err != nil {
		t.Fatal(err)
	}
	got, err = db.GetUser(ctx, user.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Password != "newsecret" {
		t.Fatalf("password after update = %q", got.Password)
	}

	if err := db.DeleteUser(ctx, user.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.GetUser(ctx, user.ID); err != ErrNotFound {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestWorkerUserUpdateDeleteNotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)
	missing := WorkerUser{ID: randomUUID(t), Name: "missing", Endpoint: "h:1", Protocol: "fix", Password: "p", Enabled: true}
	if err := db.UpdateUser(ctx, missing); err != ErrNotFound {
		t.Fatalf("update: want ErrNotFound, got %v", err)
	}
	if err := db.DeleteUser(ctx, missing.ID); err != ErrNotFound {
		t.Fatalf("delete: want ErrNotFound, got %v", err)
	}
}

func TestWorkerUserProtocolNormalization(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	for _, tc := range []struct{ in, want string }{
		{"FIX", "fix"}, {"fix", "fix"}, {"lme", "bin"}, {"BIN", "bin"},
	} {
		u := WorkerUser{ID: randomUUID(t), Name: tc.in, Endpoint: "h:1", Protocol: tc.in, Password: "p", Enabled: true}
		if err := db.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
		got, err := db.GetUser(ctx, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Protocol != tc.want {
			t.Fatalf("protocol %q stored as %q, want %q", tc.in, got.Protocol, tc.want)
		}
	}
}

func TestWorkerUserClaimReleaseAndFilter(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	// Two FIX users and one BIN user.
	fix1 := WorkerUser{ID: randomUUID(t), Name: "a-fix1", Endpoint: "h:1", Protocol: "fix", Password: "pw1", Enabled: true}
	fix2 := WorkerUser{ID: randomUUID(t), Name: "b-fix2", Endpoint: "h:2", Protocol: "fix", Password: "pw2", Enabled: true}
	bin1 := WorkerUser{ID: randomUUID(t), Name: "c-bin1", Endpoint: "h:3", Protocol: "bin", Password: "pw3", Enabled: true}
	for _, u := range []WorkerUser{fix1, fix2, bin1} {
		if err := db.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}

	lease := 30 * time.Minute
	c1, ok, err := db.ClaimUser(ctx, "", "fix", "w1", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("first fix claim returned no user")
	}
	if c1.Protocol != "fix" {
		t.Fatalf("claimed protocol = %q", c1.Protocol)
	}
	if c1.Password == "" {
		t.Fatal("claim did not include password")
	}
	if c1.Status != "IN_USE" || c1.InUseBy != "w1" || c1.LeaseExpiresAt == nil {
		t.Fatalf("claimed user state = %+v", c1)
	}

	c2, ok, err := db.ClaimUser(ctx, "", "fix", "w2", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("second fix claim returned no user")
	}
	if c2.ID == c1.ID {
		t.Fatalf("second claim returned same user %q", c2.ID)
	}

	if _, ok, err := db.ClaimUser(ctx, "", "fix", "w3", lease); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("third fix claim returned a user")
	}

	// Protocol filter: a BIN claim must return the BIN user, never a FIX one.
	cb, ok, err := db.ClaimUser(ctx, "", "bin", "wb", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("bin claim returned no user")
	}
	if cb.ID != bin1.ID || cb.Protocol != "bin" {
		t.Fatalf("bin claim = %+v, want %q", cb, bin1.ID)
	}

	// Release a FIX user and it becomes claimable again.
	if err := db.ReleaseUser(ctx, c1.ID, "w1"); err != nil {
		t.Fatal(err)
	}
	rec, ok, err := db.ClaimUser(ctx, "", "fix", "w3", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || rec.ID != c1.ID {
		t.Fatalf("re-claim after release = %+v ok=%v, want %q", rec, ok, c1.ID)
	}

	// Releasing with the wrong worker must not steal the lease.
	if err := db.ReleaseUser(ctx, c2.ID, "not-the-owner"); err != ErrNotFound {
		t.Fatalf("release by wrong worker: want ErrNotFound, got %v", err)
	}
}

func TestWorkerUserClaimSkipsDisabled(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	disabled := WorkerUser{ID: randomUUID(t), Name: "disabled", Endpoint: "h:1", Protocol: "fix", Password: "p", Enabled: false}
	if err := db.CreateUser(ctx, disabled); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := db.ClaimUser(ctx, "", "fix", "w", time.Minute); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("claimed a disabled user")
	}
}

func TestWorkerUserClaimScopedToRun(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	fixA := WorkerUser{ID: randomUUID(t), Name: "a-fix", Endpoint: "h:1", Protocol: "fix", Password: "p", Enabled: true}
	fixB := WorkerUser{ID: randomUUID(t), Name: "b-fix", Endpoint: "h:2", Protocol: "fix", Password: "p", Enabled: true}
	binC := WorkerUser{ID: randomUUID(t), Name: "c-bin", Endpoint: "h:3", Protocol: "bin", Password: "p", Enabled: true}
	for _, u := range []WorkerUser{fixA, fixB, binC} {
		if err := db.CreateUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}

	runID := randomUUID(t)
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), `DELETE FROM run_users WHERE run_id=$1`, runID)
	})
	if err := db.AddRunUsers(ctx, runID, []string{fixA.ID, binC.ID}); err != nil {
		t.Fatal(err)
	}

	lease := 30 * time.Minute
	c1, ok, err := db.ClaimUser(ctx, runID, "fix", "w1", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || c1.ID != fixA.ID {
		t.Fatalf("scoped claim = %+v ok=%v, want %q", c1, ok, fixA.ID)
	}
	if _, ok, err := db.ClaimUser(ctx, runID, "fix", "w2", lease); err != nil {
		t.Fatal(err)
	} else if ok {
		t.Fatal("scoped claim leased a user outside the run pool")
	}

	// No run_users rows means legacy fallback: any fix user can be leased.
	fallback, ok, err := db.ClaimUser(ctx, "", "fix", "w2", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || fallback.ID != fixB.ID {
		t.Fatalf("fallback claim = %+v ok=%v, want %q", fallback, ok, fixB.ID)
	}

	// Releasing the scoped user makes it claimable again for the same run.
	if err := db.ReleaseUser(ctx, c1.ID, "w1"); err != nil {
		t.Fatal(err)
	}
	again, ok, err := db.ClaimUser(ctx, runID, "fix", "w1", lease)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || again.ID != fixA.ID {
		t.Fatalf("re-claim after release = %+v ok=%v, want %q", again, ok, fixA.ID)
	}
}

func TestCreateUsersBulk(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	users := []WorkerUser{
		{ID: randomUUID(t), Name: "bulk-a", Endpoint: "h:1", Protocol: "fix", Password: "p1", Enabled: true, Status: "AVAILABLE"},
		{ID: randomUUID(t), Name: "bulk-b", Endpoint: "h:2", Protocol: "lme", Password: "p2", Enabled: false, Status: "AVAILABLE"},
		{ID: randomUUID(t), Name: "bulk-c", Endpoint: "h:3", Protocol: "bin", Password: "p3", Enabled: true},
	}
	if err := db.CreateUsers(ctx, users); err != nil {
		t.Fatal(err)
	}

	list, err := db.ListUsers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != len(users) {
		t.Fatalf("got %d users, want %d: %+v", len(list), len(users), list)
	}
	if list[0].Name != "bulk-a" || list[1].Name != "bulk-b" || list[2].Name != "bulk-c" {
		t.Fatalf("users not ordered by name: %+v", list)
	}
	if list[1].Protocol != "bin" {
		t.Fatalf("bulk-b protocol = %q, want bin", list[1].Protocol)
	}
	if list[2].Status != "AVAILABLE" {
		t.Fatalf("bulk-c status = %q, want AVAILABLE", list[2].Status)
	}
	if list[2].Password != "p3" || !list[2].Enabled {
		t.Fatalf("bulk-c = %+v", list[2])
	}
}

func TestCreateUsersAllOrNothing(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	cleanUsers(t, db)

	existing := WorkerUser{ID: randomUUID(t), Name: "existing", Endpoint: "h:1", Protocol: "fix", Password: "p", Enabled: true}
	if err := db.CreateUser(ctx, existing); err != nil {
		t.Fatal(err)
	}
	fresh := WorkerUser{ID: randomUUID(t), Name: "fresh", Endpoint: "h:2", Protocol: "fix", Password: "p", Enabled: true}
	if err := db.CreateUsers(ctx, []WorkerUser{fresh, existing}); err == nil {
		t.Fatal("expected duplicate id error")
	}
	if _, err := db.GetUser(ctx, fresh.ID); err != ErrNotFound {
		t.Fatalf("fresh user leaked after rollback: err = %v", err)
	}
}
