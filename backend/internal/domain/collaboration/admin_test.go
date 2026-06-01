package collaboration

import "testing"

func TestIsAdminOverrideRole(t *testing.T) {
	cases := []struct {
		name            string
		isPlatformAdmin bool
		roles           []string
		want            bool
	}{
		{name: "nil roles", want: false},
		{name: "teacher", roles: []string{"teacher"}, want: false},
		{name: "school admin is not override", roles: []string{"school_admin"}, want: false},
		{name: "master admin", roles: []string{"master_admin"}, want: true},
		{name: "platform flag", isPlatformAdmin: true, roles: []string{"teacher"}, want: true},
		{name: "platform role", roles: []string{"platform_admin"}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsAdminOverrideRole(tc.isPlatformAdmin, tc.roles); got != tc.want {
				t.Fatalf("IsAdminOverrideRole() = %v, want %v", got, tc.want)
			}
		})
	}
}
