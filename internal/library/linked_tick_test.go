package library

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestKeepLinkedTickReadsLibraryOnce: KeepLinked runs SyncLinked, Woken,
// keepSubagentFiles and keepProjectTrees each tick, and each loaded
// library.json for itself. One tick parses it once now, reuses that
// snapshot while the file's bytes and magpie's write counter are unchanged,
// and reads it again after an intervening write, an external edit (same
// size or not), a read error, a failed parse or a removed file. The
// recurring checks also leave the shared snapshot unchanged.
func TestKeepLinkedTickReadsLibraryOnce(t *testing.T) {
	h := sandbox(t)
	shared := filepath.Join(h, "notes.md")
	write(t, shared, "Rules.\n")
	ok(t)(SaveInstructions(InstructionsChange{Agents: []string{"codex"}, Create: &InstrSet{ID: "notes", Name: "Notes", File: shared}}))
	if _, err := SyncLinked(); err != nil {
		t.Fatal(err)
	}
	n := 0
	parses := &n
	tick := &linkedTick{parse: func(b []byte, file string) (*Library, error) {
		n++
		return parseSaved(b, file)
	}}
	run := func() {
		t.Helper()
		if _, err := syncLinked(tick); err != nil {
			t.Fatal(err)
		}
		keepWokenIn(tick)
		keepSubagentFilesIn(tick)
		keepProjectTreesIn(tick)
	}
	run()
	if *parses != 1 {
		t.Fatalf("four recurring checks parsed library.json %d times, want 1", *parses)
	}
	l1, err := tick.load()
	if err != nil || l1 == nil {
		t.Fatalf("cached load: %v %v", l1, err)
	}
	if *parses != 1 {
		t.Fatalf("an unchanged snapshot was parsed again (%d parses)", *parses)
	}

	// The checks share the parsed snapshot without changing it.
	was, err := json.Marshal(l1)
	if err != nil {
		t.Fatal(err)
	}
	raw := bytes.Clone(l1.raw)
	run()
	if *parses != 1 {
		t.Fatalf("an unchanged tick parsed library.json again (%d parses)", *parses)
	}
	l1b, err := tick.load()
	if err != nil || l1b != l1 {
		t.Fatalf("an unchanged tick replaced the snapshot: %v %v", l1b, err)
	}
	now, err := json.Marshal(l1b)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(was, now) || !bytes.Equal(raw, l1b.raw) {
		t.Fatal("a recurring check changed the shared library snapshot")
	}

	// A rewrite of the same bytes is looked at again, but is not parsed
	// again: freshness is about the bytes, not the file's time.
	b, err := os.ReadFile(path())
	if err != nil {
		t.Fatal(err)
	}
	write(t, path(), string(b))
	keepSubagentFilesIn(tick)
	if *parses != 1 {
		t.Fatalf("an identical external rewrite was parsed again (%d parses)", *parses)
	}

	// An external edit between two checks is read again, not served from
	// the snapshot of the earlier check.
	var disk Library
	if err := json.Unmarshal(b, &disk); err != nil {
		t.Fatal(err)
	}
	disk.Skills = append(disk.Skills, &Skill{Name: "external", Agents: []string{}})
	b, err = json.Marshal(&disk)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path(), string(b))
	keepSubagentFilesIn(tick)
	if *parses != 2 {
		t.Fatalf("after an external edit: %d parses, want 2", *parses)
	}
	l2, err := tick.load()
	var got2 *Skill
	if l2 != nil {
		got2 = l2.skill("external")
	}
	if err != nil || got2 == nil {
		t.Fatalf("external edit not read: %v, skill %v", err, got2)
	}
	if *parses != 2 {
		t.Fatalf("the external snapshot was parsed again (%d parses)", *parses)
	}

	// A same-size external edit is caught too.
	changed := bytes.Replace(b, []byte(`"external"`), []byte(`"externax"`), 1)
	if bytes.Equal(changed, b) {
		t.Fatal("fixture has no external skill name to change")
	}
	write(t, path(), string(changed))
	keepSubagentFilesIn(tick)
	if *parses != 3 {
		t.Fatalf("after a same-size external edit: %d parses, want 3", *parses)
	}
	l2b, err := tick.load()
	var got2b *Skill
	if l2b != nil {
		got2b = l2b.skill("externax")
	}
	if err != nil || got2b == nil {
		t.Fatalf("same-size external edit not read: %v, skill %v", err, got2b)
	}
	if *parses != 3 {
		t.Fatalf("the same-size external snapshot was parsed again (%d parses)", *parses)
	}

	// A write magpie makes between two checks invalidates the snapshot
	// even without another helper having looked at it first.
	if _, err := SaveInstructions(InstructionsChange{Create: &InstrSet{ID: "second", Name: "Second"}}); err != nil {
		t.Fatal(err)
	}
	before := *parses
	keepProjectTreesIn(tick)
	if *parses != before+1 {
		t.Fatalf("after magpie's write: %d parses, want %d", *parses, before+1)
	}
	l3, err := tick.load()
	var got3 *InstrSet
	if l3 != nil {
		got3 = l3.instrSet("second")
	}
	if err != nil || got3 == nil {
		t.Fatalf("intervening write not read: %v, set %v", err, got3)
	}
	if *parses != before+1 {
		t.Fatalf("the snapshot after magpie's write was parsed again (%d parses)", *parses)
	}

	// A read that doesn't parse is an error, never the earlier snapshot.
	write(t, path(), "{not json")
	if _, err := syncLinked(tick); err == nil {
		t.Fatal("invalid library.json was served as a snapshot")
	}
	if tick.lib != nil {
		t.Fatal("a failed parse kept the old snapshot")
	}
	write(t, path(), `{"skills":[{"name":"after-fail","agents":[]}]}`)
	l4, err := tick.load()
	var got4 *Skill
	if l4 != nil {
		got4 = l4.skill("after-fail")
	}
	if err != nil || got4 == nil {
		t.Fatalf("after a failed parse: %v %v", l4, err)
	}

	// A read that fails is an error too, never the earlier snapshot.
	if err := os.Remove(path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path(), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLinked(tick); err == nil {
		t.Fatal("a directory at library.json was read as a snapshot")
	}
	if tick.lib != nil {
		t.Fatal("a failed read kept the old snapshot")
	}
	if err := os.Remove(path()); err != nil {
		t.Fatal(err)
	}
	write(t, path(), `{"skills":[{"name":"after-read-error","agents":[]}]}`)
	l4b, err := tick.load()
	var got4b *Skill
	if l4b != nil {
		got4b = l4b.skill("after-read-error")
	}
	if err != nil || got4b == nil {
		t.Fatalf("after a failed read: %v %v", l4b, err)
	}

	// Removing library.json loads an empty one, not the old snapshot.
	if err := os.Remove(path()); err != nil {
		t.Fatal(err)
	}
	if _, err := syncLinked(tick); err != nil {
		t.Fatal(err)
	}
	l5, err := tick.load()
	if err != nil || l5 == nil || len(l5.Skills) != 0 {
		t.Fatalf("after library.json was removed: %v %v", l5, err)
	}
}

// BenchmarkKeepLinkedLibraryReads is the four library.json readers
// KeepLinked runs each tick, over one 50 KB library.json. "recent" is a
// file just written, which filememo re-reads and compares on each look;
// "settled" is older than filememo's byte-keeping window, where it answers
// from the kept bytes after a stat. Both parse once per tick.
func BenchmarkKeepLinkedLibraryReads(b *testing.B) {
	for _, tc := range []struct {
		name string
		age  time.Duration
	}{
		{"recent", 0},
		{"settled", -time.Minute},
	} {
		b.Run(tc.name, func(b *testing.B) {
			h := b.TempDir()
			b.Setenv("HOME", h)
			b.Setenv("USERPROFILE", h)
			b.Setenv("XDG_CONFIG_HOME", filepath.Join(h, ".config"))
			l := &Library{}
			for i := range 100 {
				l.MCP = append(l.MCP, &Server{Name: fmt.Sprintf("server-%03d", i), Transport: "http", URL: fmt.Sprintf("https://example.invalid/mcp/%d", i), Agents: []string{"codex", "claude"}})
			}
			for i := range 200 {
				l.Skills = append(l.Skills, &Skill{Name: fmt.Sprintf("skill-%03d", i), From: fmt.Sprintf("https://example.invalid/repo/%d", i), Agents: []string{"codex", "claude"}})
			}
			for i := range 20 {
				l.Subagents = append(l.Subagents, &Subagent{Name: fmt.Sprintf("agent-%03d", i), Description: "a subagent", Prompt: "do things", Agents: []string{"codex", "claude"}})
			}
			b2, err := json.Marshal(l)
			if err != nil {
				b.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(path()), 0o755); err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(path(), b2, 0o600); err != nil {
				b.Fatal(err)
			}
			if tc.age != 0 {
				old := time.Now().Add(tc.age)
				if err := os.Chtimes(path(), old, old); err != nil {
					b.Fatal(err)
				}
			}
			parses := 0
			parse := func(b []byte, file string) (*Library, error) {
				parses++
				return parseSaved(b, file)
			}
			b.ReportAllocs()
			ops := 0
			for b.Loop() {
				ops++
				tick := &linkedTick{parse: parse}
				if _, err := syncLinked(tick); err != nil {
					b.Fatal(err)
				}
				keepWokenIn(tick)
				keepSubagentFilesIn(tick)
				keepProjectTreesIn(tick)
			}
			if parses != ops {
				b.Fatalf("parsed library.json %d times for %d ticks", parses, ops)
			}
			if ops > 0 {
				b.ReportMetric(float64(parses)/float64(ops), "parses/op")
			}
		})
	}
}
