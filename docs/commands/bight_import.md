## bight import

Add env_files entries from another tool's file

### Synopsis

Adds env_files entries to the repo config from another tool's file. Without
a repo config, .bight.yml is created at the worktree root.

Formats (--format, default worktreeinclude):

  worktreeinclude  Reads .worktreeinclude at the root of the current worktree
                   and selects the files in the main worktree that match one
                   of its patterns and are ignored by git. Each selected file
                   without an env_files entry gets one, seeded from the same
                   path in the main worktree:

                     - path: .env
                       copy: .env

```
bight import [flags]
```

### Examples

```
  bight import
  bight import --dry-run
```

### Options

```
      --dry-run         Print the env_files entries that would be added without modifying any files
      --format string   File format: worktreeinclude (default "worktreeinclude")
  -h, --help            help for import
```

### Options inherited from parent commands

```
      --config string   Path to config file (default: .bight.yml)
```

### SEE ALSO

* [bight](bight.md)	 - Patch .env files on git branch checkout

