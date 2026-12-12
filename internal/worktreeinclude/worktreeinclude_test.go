package worktreeinclude

import (
	"testing"
)

func TestPattern(t *testing.T) {
	cases := map[string]string{
		".env":             ".env",
		"config/.env":      "config/.env",
		"./.env":           ".env",
		"#notes":           `\#notes`,
		"!important":       `\!important`,
		"a!b":              "a!b",
		"weird*name?[1]":   `weird\*name\?\[1]`,
		`back\slash`:       `back\\slash`,
		"trailing space  ": `trailing space\ \ `,
	}
	for in, want := range cases {
		if got := Pattern(in); got != want {
			t.Errorf("Pattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContains(t *testing.T) {
	data := []byte("# copied files\n.env\r\n/config/.env.local\n!.env.example\n")
	for p, want := range map[string]bool{
		".env":              true,
		"config/.env.local": true,
		".env.example":      false,
		".env.local":        false,
		"copied files":      false,
	} {
		if got := Contains(data, p); got != want {
			t.Errorf("Contains(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestAppend(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"empty", "", ".env\nconfig/.env\n"},
		{"trailing newline", "# local\n", "# local\n.env\nconfig/.env\n"},
		{"no trailing newline", "# local", "# local\n.env\nconfig/.env\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := string(Append([]byte(c.in), []string{".env", "config/.env"}))
			if got != c.want {
				t.Errorf("Append() = %q, want %q", got, c.want)
			}
		})
	}
}
