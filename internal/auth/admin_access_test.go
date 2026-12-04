package auth

import "testing"

func TestAllowsAdminAccessPermissionBoundary(t *testing.T) {
	cases := []struct {
		name   string
		caller *AuthResult
		strict bool
		want   bool
	}{
		{name: "open compatibility", want: true},
		{name: "open strict", strict: true},
		{name: "legacy compatibility", caller: &AuthResult{Identity: "operator"}, want: true},
		{name: "legacy strict", caller: &AuthResult{Identity: "operator"}, strict: true},
		{name: "explicit admin", caller: &AuthResult{Permissions: []string{"admin"}}, strict: true, want: true},
		{name: "admin with scoped roles", caller: &AuthResult{Permissions: []string{GovernanceReadPermission, "admin"}}, strict: true, want: true},
		{name: "reader", caller: &AuthResult{Permissions: []string{"read"}}},
		{name: "writer", caller: &AuthResult{Permissions: []string{"write"}}},
		{name: "reader and writer", caller: &AuthResult{Permissions: []string{"read", "write"}}},
		{name: "review reader", caller: &AuthResult{TenantID: "tenant-a", Permissions: []string{GovernanceReadPermission}}},
		{name: "review approver", caller: &AuthResult{TenantID: "tenant-a", Permissions: []string{GovernanceApprovePermission}}},
		{name: "agent runner", caller: &AuthResult{Permissions: []string{"agents:example:run"}}},
		{name: "agent observer", caller: &AuthResult{Permissions: []string{"agents:example:observe"}}},
		{name: "unrecognized role", caller: &AuthResult{Permissions: []string{"runner"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := AllowsAdminAccess(tc.caller, tc.strict); got != tc.want {
				t.Fatalf("AllowsAdminAccess() = %v, want %v", got, tc.want)
			}
		})
	}
}
