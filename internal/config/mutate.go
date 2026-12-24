package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"gopkg.in/yaml.v3"
)

// File is a strict-loaded Config file that retains what it loaded — the
// exact bytes and the symlink-resolved target path — so AppendKeyBinding can
// build the prospective content from that same load and abort when the file
// changed on disk in between (for example while guided prompts were running,
// which is when the concurrent-edit window is widest).
//
// The retained load is the byte-compare baseline: creation loads once before
// prompting and mutates from that load, so any on-disk change since is
// aborted rather than clobbered.
type File struct {
	// Config is the strict-validated content as loaded. AppendKeyBinding
	// updates it after each successful mutation, so the handle stays coherent
	// across repeated mutations.
	Config Config

	path   string
	target string
	raw    []byte
}

// LoadFile strict-loads the Config file at path with the same semantics and
// error texts as Load — both share the readAndParse body, so the pinned
// texts have one source — and additionally retains the exact bytes and the
// symlink-resolved target for a later safe mutation.
func LoadFile(path string) (*File, error) {
	raw, cfg, err := readAndParse(path)
	if err != nil {
		return nil, err
	}
	target, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, readError(path, err)
	}
	return &File{Config: cfg, path: path, target: target, raw: raw}, nil
}

// Path returns the path as given to LoadFile, or the resolved Global config
// path for a File from LoadGlobalFile.
func (f *File) Path() string { return f.path }

// LoadGlobalFile resolves the Global config path and strict-loads it like
// LoadGlobal, retaining the mutation state. Errors are identical to
// LoadGlobal, including the missing-config first-run error.
func LoadGlobalFile(getenv func(string) string, userConfigDir func() (string, error)) (*File, error) {
	path, err := ResolvePath(getenv, userConfigDir)
	if err != nil {
		return nil, err
	}
	file, err := LoadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, noConfigError(path)
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

// AppendKeyBinding appends one Key binding to the key bindings of the
// Profile at profileIndex (its position in Config.Profiles, which is document
// order), creating the list when the profile has none. It never creates
// Profiles, never reorders entries, and never rewrites other profiles. The
// mutation prints nothing on success.
//
// The prospective content is built in memory from the retained load as a
// YAML node round-trip re-encoded with 2-space indent — typed struct
// re-encode is deliberately not used: it destroys comments, expands flow
// style, and injects zero-value fields. Comments, mapping order, and flow
// styles survive; a flow-style list keeps its style and the new entry
// inherits it. Indentation, blank lines, and comment spacing normalize on
// the first mutation only; encoder output is idempotent, so later mutations
// produce minimal diffs.
//
// The prospective content is strict-validated with the same loader before
// anything is written. The write then stages a temp file in the target's
// directory (install-script pattern .<base>.new.<pid>) with the original
// file's mode, fsyncs it, byte-compares the on-disk file against the
// retained load, and atomically renames. Any failure removes the staged temp
// file and leaves the original byte-identical; there are no backup or lock
// files. Symlinks are resolved at load: mode stat, byte-compare, and rename
// apply to the target, and the link itself is never replaced.
func (f *File) AppendKeyBinding(profileIndex int, binding KeyBinding) error {
	content, cfg, err := f.prospective(profileIndex, binding)
	if err != nil {
		return err
	}
	if err := f.writeAtomically(content); err != nil {
		return err
	}
	f.raw = content
	f.Config = cfg
	return nil
}

// prospective builds the prospective file content in memory and
// strict-validates it with the same loader, returning the content and the
// parsed Config.
func (f *File) prospective(profileIndex int, binding KeyBinding) ([]byte, Config, error) {
	// The node tree is re-derived from the retained bytes on every mutation,
	// so a failed append never leaves the handle half-mutated.
	var doc yaml.Node
	if err := yaml.Unmarshal(f.raw, &doc); err != nil {
		// Unreachable: f.raw strict-validates by construction (LoadFile and
		// every successful AppendKeyBinding guarantee it).
		return nil, Config{}, writeError(f.path, err)
	}

	var profiles *yaml.Node
	profileCount := 0
	if len(doc.Content) > 0 && doc.Content[0].Kind == yaml.MappingNode {
		if value := mappingValue(doc.Content[0], "profiles"); value != nil && value.Kind == yaml.SequenceNode {
			profiles = value
			profileCount = len(value.Content)
		}
	}
	if profileIndex < 0 || profileIndex >= profileCount {
		return nil, Config{}, fmt.Errorf("profile index %d out of range: config has %d profiles", profileIndex, profileCount)
	}
	profile := profiles.Content[profileIndex]
	if profile.Kind != yaml.MappingNode {
		// Unreachable: the strict loader only accepts mapping profiles.
		return nil, Config{}, writeError(f.path, fmt.Errorf("profile %d is not a mapping", profileIndex))
	}

	bindings := mappingValue(profile, "key_bindings")
	switch {
	case bindings == nil:
		// The profile has no key_bindings yet: add the key plus a new
		// sequence at the end of the profile's mapping, inheriting the
		// profile's flow style so flow mappings stay valid.
		sequence := &yaml.Node{Kind: yaml.SequenceNode}
		if profile.Style&yaml.FlowStyle != 0 {
			sequence.Style = yaml.FlowStyle
		}
		profile.Content = append(profile.Content, scalarNode("key_bindings"), sequence)
		bindings = sequence
	case bindings.Kind == yaml.SequenceNode:
		// Existing list: keep it exactly as it is, style included.
	case bindings.Tag == "!!null":
		// An empty or null key_bindings becomes the list in place, keeping
		// its position in the mapping and any attached comment.
		bindings.Kind = yaml.SequenceNode
		bindings.Tag = ""
		bindings.Value = ""
		if profile.Style&yaml.FlowStyle != 0 {
			bindings.Style = yaml.FlowStyle
		}
	default:
		// Unreachable: the strict loader rejects non-list key_bindings.
		return nil, Config{}, writeError(f.path, fmt.Errorf("profile %d key_bindings is not a list", profileIndex))
	}

	flow := bindings.Style&yaml.FlowStyle != 0
	bindings.Content = append(bindings.Content, bindingNode(binding, flow))

	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(2)
	if err := encoder.Encode(&doc); err != nil {
		return nil, Config{}, writeError(f.path, err)
	}
	if err := encoder.Close(); err != nil {
		return nil, Config{}, writeError(f.path, err)
	}
	content := buf.Bytes()

	cfg, err := parse(content)
	if err != nil {
		return nil, Config{}, fmt.Errorf("new config failed validation: %w", err)
	}
	return content, cfg, nil
}

// writeAtomically replaces the target file with content: stage a temp file
// in the same directory under the install script's pattern with the original
// file's mode, fsync it, byte-compare the on-disk file against the retained
// load, then atomically rename. Every failure removes the staged temp file
// (when this call created it) and leaves the original byte-identical.
func (f *File) writeAtomically(content []byte) error {
	info, err := os.Stat(f.target)
	if err != nil {
		return writeError(f.path, err)
	}
	staged := filepath.Join(filepath.Dir(f.target),
		"."+filepath.Base(f.target)+".new."+strconv.Itoa(os.Getpid()))
	tmp, err := os.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode())
	if err != nil {
		return writeError(f.path, err)
	}
	// The staged file is ours from here on: every failure path removes it.
	// fail closes and removes the staged file and returns the error it is
	// given, so each path below only chooses what to report — the pinned
	// write context for failures, the bare concurrent-change abort.
	fail := func(err error) error {
		_ = tmp.Close()
		_ = os.Remove(staged)
		return err
	}
	// Chmod after creation defeats the umask so the original mode is
	// preserved exactly, not just masked by it.
	if err := tmp.Chmod(info.Mode()); err != nil {
		return fail(writeError(f.path, err))
	}
	if _, err := tmp.Write(content); err != nil {
		return fail(writeError(f.path, err))
	}
	if err := tmp.Sync(); err != nil {
		return fail(writeError(f.path, err))
	}
	if err := tmp.Close(); err != nil {
		return fail(writeError(f.path, err))
	}

	current, err := os.ReadFile(f.target)
	if err != nil {
		return fail(writeError(f.path, err))
	}
	if !bytes.Equal(current, f.raw) {
		return fail(errors.New("config changed on disk during creation; no changes written"))
	}

	if err := replaceFile(staged, f.target); err != nil {
		return fail(writeError(f.path, err))
	}
	return nil
}

func writeError(path string, err error) error {
	return fmt.Errorf("write config %q: %w", path, err)
}

// mappingValue returns the value node for key in a mapping node, or nil when
// the key is absent.
func mappingValue(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

// bindingNode builds the YAML node for a new Key binding. The label is
// omitted when nil or blank per LabelOrCommand — the single source of the
// load-time fallback to the command text; confirm and interactive are omitted
// when false, mirroring their load-time defaults, so the appended entry stays
// minimal. A flow-style list passes flow so the new entry inherits the list's
// style.
func bindingNode(binding KeyBinding, flow bool) *yaml.Node {
	content := []*yaml.Node{scalarNode("key"), scalarNode(binding.Key)}
	if label, present := LabelOrCommand(binding.Label, binding.Command); present {
		content = append(content, scalarNode("label"), scalarNode(label))
	}
	content = append(content, scalarNode("command"), scalarNode(binding.Command))
	if binding.Confirm {
		content = append(content, scalarNode("confirm"), trueNode())
	}
	if binding.Interactive {
		content = append(content, scalarNode("interactive"), trueNode())
	}
	node := &yaml.Node{Kind: yaml.MappingNode, Content: content}
	if flow {
		node.Style = yaml.FlowStyle
	}
	return node
}

func scalarNode(value string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
}

// trueNode is the node for an explicit true. False booleans are omitted
// entirely (their load-time default), so only the true spelling is built.
func trueNode() *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: "true"}
}
