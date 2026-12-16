package store

import (
	"context"
	"testing"
)

func TestListUsers(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	if _, err := s.CreateUser(ctx, "ana", "Ana", "hashedpw", "admin"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}
	if _, err := s.CreateUser(ctx, "rodolfo", "Rodolfo", "hashedpw", "vendedor"); err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	users, err := s.ListUsers(ctx, "", "", nil)
	if err != nil {
		t.Fatalf("ListUsers: %v", err)
	}
	if len(users) != 2 {
		t.Fatalf("ListUsers = %d users, want 2", len(users))
	}
	// Ordered by username: "ana" before "rodolfo".
	if users[0].Username != "ana" || users[1].Username != "rodolfo" {
		t.Fatalf("ListUsers order = %+v", users)
	}
}

func TestSetUserDisabledByID(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateUser(ctx, "rodolfo", "Rodolfo", "hashedpw", "vendedor")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if err := s.SetUserDisabled(ctx, id, true); err != nil {
		t.Fatalf("SetUserDisabled(true): %v", err)
	}
	u, err := s.UserByID(ctx, id)
	if err != nil || u == nil || u.DisabledAt == nil {
		t.Fatalf("UserByID after disable = %+v, %v; want disabled", u, err)
	}

	if err := s.SetUserDisabled(ctx, id, false); err != nil {
		t.Fatalf("SetUserDisabled(false): %v", err)
	}
	u, err = s.UserByID(ctx, id)
	if err != nil || u == nil || u.DisabledAt != nil {
		t.Fatalf("UserByID after re-enable = %+v, %v; want enabled", u, err)
	}
}

func TestSetUserRole(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()

	id, err := s.CreateUser(ctx, "rodolfo", "Rodolfo", "hashedpw", "vendedor")
	if err != nil {
		t.Fatalf("CreateUser: %v", err)
	}

	if err := s.SetUserRole(ctx, id, "admin"); err != nil {
		t.Fatalf("SetUserRole: %v", err)
	}
	u, err := s.UserByID(ctx, id)
	if err != nil || u == nil || u.Role != "admin" {
		t.Fatalf("UserByID after role change = %+v, %v; want role admin", u, err)
	}
}

// The gastos permission (#96) is off for a new user, independent of the role, reaches
// the session user and goes to the audit log.
func TestSetUserApprovesExpenses(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	id, err := s.CreateUser(ctx, "emilio", "Emilio", "hashedpw", "vendedor")
	if err != nil {
		t.Fatal(err)
	}
	if u, _ := s.UserByID(ctx, id); u.ApprovesExpenses {
		t.Fatal("a new user approves gastos")
	}
	if err := s.SetUserApprovesExpenses(ctx, id, true); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.UserByID(ctx, id); !u.ApprovesExpenses || u.Role != RoleVendedor {
		t.Errorf("after turning it on: %+v", u)
	}
	if err := s.CreateSession(ctx, id, "tok"); err != nil {
		t.Fatal(err)
	}
	if su, err := s.SessionUser(ctx, "tok"); err != nil || su == nil || !su.ApprovesExpenses {
		t.Errorf("session user = %+v, %v", su, err)
	}
	if users, err := s.ListUsers(ctx, "", "", Filters{"gastos": {"si"}}); err != nil || len(users) != 1 || users[0].ID != id {
		t.Errorf("gastos filter = %+v, %v", users, err)
	}
	var logged int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_log WHERE table_name = 'users' AND row_key = ?
		AND json_extract(new_values, '$.approves_expenses') = 1 AND json_extract(old_values, '$.approves_expenses') = 0`, id).Scan(&logged); err != nil || logged != 1 {
		t.Errorf("audit rows = %d, %v", logged, err)
	}
	if err := s.SetUserApprovesExpenses(ctx, id, false); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.UserByID(ctx, id); u.ApprovesExpenses {
		t.Error("still on after turning it off")
	}
}
