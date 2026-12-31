package model

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func TestEffectiveRole(t *testing.T) {
	tests := map[string]string{
		"":          RoleUser,
		"USER":      RoleUser,
		"ADMIN":     RoleAdmin,
		"admin":     RoleUser,
		"SUPERUSER": RoleUser,
	}
	for role, want := range tests {
		user := User{Role: role}
		if got := user.EffectiveRole(); got != want {
			t.Errorf("role %q: got %q, want %q", role, got, want)
		}
	}
}

func TestAccountWithoutRoleIsUser(t *testing.T) {
	data, err := bson.Marshal(bson.D{{Key: "_id", Value: "u1"}, {Key: "storageUsedBytes", Value: int64(0)}})
	if err != nil {
		t.Fatal(err)
	}
	var user User
	if err := bson.Unmarshal(data, &user); err != nil {
		t.Fatal(err)
	}
	if got := user.EffectiveRole(); got != RoleUser {
		t.Fatalf("got %q, want %q", got, RoleUser)
	}
}
