## bight export

Write env_files entries to another tool's file

### Synopsis

Writes env_files entries to another tool's file.

Formats (--format, default worktreeinclude):

  worktreeinclude  Appends a line to .worktreeinclude at the root of the
                   current worktree for each env_files entry whose copy
                   source is the same path in the main worktree (path: .env
                   with copy: .env). Lines already present are kept as they
                   are. Entries without a copy source, or seeded from another
                   path, have no .worktreeinclude form and are reported as
                   skipped. A warning names exported files that git does not
                   ignore, since tools that read .worktreeinclude copy only
                   ignored files.

With --stdout, the output for every exportable entry is printed and no file
is written.

```
bight export [flags]
```

### Examples

```
  bight export
  bight export --stdout
```

### Options

```
      --format string   File format: worktreeinclude (default "worktreeinclude")
  -h, --help            help for export
      --stdout          Print the output for every exportable entry instead of writing the file
```

### Options inherited from parent commands

```
      --config string   Path to config file (default: .bight.yml)
```

### SEE ALSO

* [bight](bight.md)	 - Patch .env files on git branch checkout

