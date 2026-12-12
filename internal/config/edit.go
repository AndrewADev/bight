package config

import (
	"bytes"
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

// GenerateCopies returns the contents of a fresh .bight.yml with one
// env_files entry per path, each seeded from the same path in the main
// worktree.
func GenerateCopies(project string, paths []string) (string, error) {
	out, err := AppendCopyEntries([]byte("project: "+scalar(project)+"\n"), paths)
	return string(out), err
}

// CopyEntries returns the env_files items for paths, each line prefixed
// with indent, as AppendCopyEntries writes them.
func CopyEntries(paths []string, indent string) string {
	var sb strings.Builder
	for _, p := range paths {
		v := scalar(p)
		fmt.Fprintf(&sb, "%s- path: %s\n%s  copy: %s\n", indent, v, indent, v)
	}
	return sb.String()
}

// AppendCopyEntries returns data, the contents of a .bight.yml, with an
// env_files entry added for each path: `path: <p>` and `copy: <p>`. The
// entries go after the last line of the env_files block sequence, indented
// like its items; the rest of data is unchanged. Without an env_files key,
// one is added at the end.
func AppendCopyEntries(data []byte, paths []string) ([]byte, error) {
	if len(paths) == 0 {
		return data, nil
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	lines := strings.SplitAfter(string(data), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	key, value := envFilesNode(&doc)
	var insertAt int
	var block string
	switch {
	case key == nil:
		insertAt = len(lines)
		block = "env_files:\n" + CopyEntries(paths, "  ")
	case value.Kind == yaml.SequenceNode && value.Style&yaml.FlowStyle == 0 && len(value.Content) > 0:
		first := lines[value.Content[0].Line-1]
		dash := strings.Index(first, "-")
		if dash < 0 {
			return nil, fmt.Errorf("env_files: cannot locate the first item's dash on line %d", value.Content[0].Line)
		}
		insertAt = lastLine(value)
		block = CopyEntries(paths, first[:dash])
	case value.Kind == yaml.ScalarNode && value.Tag == "!!null" && value.Line == key.Line && value.Value == "":
		insertAt = key.Line
		block = CopyEntries(paths, strings.Repeat(" ", key.Column-1)+"  ")
	default:
		return nil, fmt.Errorf("env_files on line %d is not a block sequence; add the entries by hand", key.Line)
	}

	var out bytes.Buffer
	for _, l := range lines[:insertAt] {
		out.WriteString(l)
	}
	if insertAt > 0 && !strings.HasSuffix(lines[insertAt-1], "\n") {
		out.WriteByte('\n')
	}
	out.WriteString(block)
	for _, l := range lines[insertAt:] {
		out.WriteString(l)
	}
	return out.Bytes(), nil
}

// envFilesNode returns the env_files key and value of the top-level mapping
// in doc, or nils when there is none.
func envFilesNode(doc *yaml.Node) (key, value *yaml.Node) {
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return nil, nil
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return nil, nil
	}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "env_files" {
			return root.Content[i], root.Content[i+1]
		}
	}
	return nil, nil
}

// lastLine returns the 1-based number of the last line n spans.
func lastLine(n *yaml.Node) int {
	end := n.Line
	if n.Kind == yaml.ScalarNode && n.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		end += strings.Count(strings.TrimSuffix(n.Value, "\n"), "\n") + 1
	}
	for _, c := range n.Content {
		end = max(end, lastLine(c))
	}
	return end
}

// scalar returns s as a YAML plain or quoted scalar.
func scalar(s string) string {
	out, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimSuffix(string(out), "\n")
}
