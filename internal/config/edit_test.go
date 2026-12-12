package config

import (
	"strings"
	"testing"

	"go.yaml.in/yaml/v4"
)

func TestAppendCopyEntries(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{
			name: "after last item, rest unchanged",
			in: `project: myapp

# shared defaults
defaults:
  branch_template: "{{.Project}}_{{.Branch}}"  # aligned comment

env_files:
  - path: .env
    backup: true             # write .env.bak
    vars:
      - name: DB_NAME
        strategy: template
        on: checkout
`,
			want: `project: myapp

# shared defaults
defaults:
  branch_template: "{{.Project}}_{{.Branch}}"  # aligned comment

env_files:
  - path: .env
    backup: true             # write .env.bak
    vars:
      - name: DB_NAME
        strategy: template
        on: checkout
  - path: .env.local
    copy: .env.local
`,
		},
		{
			name: "env_files before another key, compact indent",
			in: `env_files:
- path: .env
  copy: .env

defaults:
  collect-comments: all
`,
			want: `env_files:
- path: .env
  copy: .env
- path: .env.local
  copy: .env.local

defaults:
  collect-comments: all
`,
		},
		{
			name: "last item has a block scalar",
			in: `env_files:
  - path: .env
    note: |
      line one
      line two
project: myapp
`,
			want: `env_files:
  - path: .env
    note: |
      line one
      line two
  - path: .env.local
    copy: .env.local
project: myapp
`,
		},
		{
			name: "no env_files key",
			in:   "project: myapp",
			want: "project: myapp\nenv_files:\n  - path: .env.local\n    copy: .env.local\n",
		},
		{
			name: "empty env_files",
			in:   "project: myapp\nenv_files:\ndefaults: {}\n",
			want: "project: myapp\nenv_files:\n  - path: .env.local\n    copy: .env.local\ndefaults: {}\n",
		},
		{
			name: "empty file",
			in:   "",
			want: "env_files:\n  - path: .env.local\n    copy: .env.local\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := AppendCopyEntries([]byte(c.in), []string{".env.local"})
			if err != nil {
				t.Fatalf("AppendCopyEntries: %v", err)
			}
			if string(got) != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
			var cfg Config
			if err := yaml.Unmarshal(got, &cfg); err != nil {
				t.Fatalf("result does not parse: %v", err)
			}
			last := cfg.EnvFiles[len(cfg.EnvFiles)-1]
			if last.Path != ".env.local" || last.Copy == nil || last.Copy.Source != ".env.local" {
				t.Errorf("last entry = %+v, want path and copy .env.local", last)
			}
		})
	}
}

func TestAppendCopyEntries_FlowSequence(t *testing.T) {
	_, err := AppendCopyEntries([]byte("env_files: [{path: .env}]\n"), []string{".env.local"})
	if err == nil || !strings.Contains(err.Error(), "not a block sequence") {
		t.Errorf("err = %v, want a block sequence error", err)
	}
}

func TestGenerateCopies_QuotesValues(t *testing.T) {
	got, err := GenerateCopies("my: app", []string{"#odd.env"})
	if err != nil {
		t.Fatal(err)
	}
	var cfg Config
	if err := yaml.Unmarshal([]byte(got), &cfg); err != nil {
		t.Fatalf("result does not parse: %v\n%s", err, got)
	}
	if cfg.Project != "my: app" || cfg.EnvFiles[0].Path != "#odd.env" || cfg.EnvFiles[0].Copy.Source != "#odd.env" {
		t.Errorf("parsed %+v from:\n%s", cfg, got)
	}
}
