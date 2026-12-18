package netrc

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestSetMachine(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		expected string
	}{
		{
			name:     "an entry is written to an empty file",
			content:  "",
			expected: "machine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "an entry is appended after other machines",
			content:  "machine github.com login user password secret\n",
			expected: "machine github.com login user password secret\nmachine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "an entry is appended on a new line when the file does not end with one",
			content:  "machine github.com login user password secret",
			expected: "machine github.com login user password secret\nmachine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "an existing entry is replaced",
			content:  "machine depot.example.com\n  login depot\n  password old\n",
			expected: "machine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "an existing entry on one line is replaced",
			content:  "machine depot.example.com login depot password old\n",
			expected: "machine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "entries around the replaced entry are preserved",
			content:  "machine a.example.com login a password a\n\nmachine depot.example.com login depot password old account x\n\nmachine b.example.com login b password b\n",
			expected: "machine a.example.com login a password a\n\nmachine depot.example.com\n  login depot\n  password new\n\nmachine b.example.com login b password b\n",
		},
		{
			name:     "only the first entry for the machine is replaced",
			content:  "machine depot.example.com login depot password old\nmachine depot.example.com login depot password older\n",
			expected: "machine depot.example.com\n  login depot\n  password new\nmachine depot.example.com login depot password older\n",
		},
		{
			name:     "machines with the same name as a value are not matched",
			content:  "machine a.example.com login depot.example.com password a\n",
			expected: "machine a.example.com login depot.example.com password a\nmachine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "an entry is added before the default entry",
			content:  "machine a.example.com login a password a\ndefault login anonymous password user@example.com\n",
			expected: "machine a.example.com login a password a\nmachine depot.example.com\n  login depot\n  password new\ndefault login anonymous password user@example.com\n",
		},
		{
			name:     "an entry followed by the default entry is replaced",
			content:  "machine depot.example.com login depot password old\ndefault login anonymous password user@example.com\n",
			expected: "machine depot.example.com\n  login depot\n  password new\ndefault login anonymous password user@example.com\n",
		},
		{
			name:     "comments are preserved",
			content:  "# depot\nmachine depot.example.com login depot password old\n# github\nmachine github.com login user password secret\n",
			expected: "# depot\nmachine depot.example.com\n  login depot\n  password new\n# github\nmachine github.com login user password secret\n",
		},
		{
			name:     "machine names in comments are not matched",
			content:  "# machine depot.example.com login depot password old\n",
			expected: "# machine depot.example.com login depot password old\nmachine depot.example.com\n  login depot\n  password new\n",
		},
		{
			name:     "macros after the entry are preserved",
			content:  "machine depot.example.com login depot password old\nmacdef init\nmachine depot.example.com\n\nmachine github.com login user password secret\n",
			expected: "machine depot.example.com\n  login depot\n  password new\nmacdef init\nmachine depot.example.com\n\nmachine github.com login user password secret\n",
		},
		{
			name:     "machine names in macros are not matched",
			content:  "machine a.example.com login a password a\nmacdef init\nmachine depot.example.com login depot password old\n\n",
			expected: "machine a.example.com login a password a\nmacdef init\nmachine depot.example.com login depot password old\n\nmachine depot.example.com\n  login depot\n  password new\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SetMachine(tt.content, "depot.example.com", "depot", "new")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tt.expected, got); diff != "" {
				t.Errorf("unexpected content (-expected +got):\n%s", diff)
			}
		})
	}
}

func TestSetMachineRejectsValuesThatCannotBeWritten(t *testing.T) {
	tests := []struct {
		name     string
		machine  string
		login    string
		password string
	}{
		{name: "empty machines are rejected", machine: "", login: "depot", password: "token"},
		{name: "logins that contain spaces are rejected", machine: "depot.example.com", login: "de pot", password: "token"},
		{name: "passwords that contain newlines are rejected", machine: "depot.example.com", login: "depot", password: "to\nken"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := SetMachine("", tt.machine, tt.login, tt.password); err == nil {
				t.Fatal("expected an error, got nil")
			}
		})
	}
}
