package snapshot

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"shelldrift.local/shelldrift/internal/compare"
	"shelldrift.local/shelldrift/internal/probe"
	"shelldrift.local/shelldrift/internal/project"
)

// Include the two reads and validation in the timing. Never spawn a runtime.
func BenchmarkStoredComparison(b *testing.B) {
	_, s, ref := fixture(b)
	_, other, cur := fixture(b)
	cur.Scope = ref.Scope
	other.file = filepath.Join(other.dir, ref.Project+".json")
	cur.Tools[0].Version = "20.0.0"
	if err := s.Save(ref, false); err != nil {
		b.Fatal(err)
	}
	if err := other.Save(cur, false); err != nil {
		b.Fatal(err)
	}
	dir := b.TempDir()
	file := filepath.Join(dir, ".node-version")
	if err := os.WriteFile(file, []byte("22"), 0600); err != nil {
		b.Fatal(err)
	}
	rules := project.Requirements{}
	rules.Read(file)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a, err := s.Read()
		if err != nil {
			b.Fatal(err)
		}
		c, err := other.Read()
		if err != nil {
			b.Fatal(err)
		}
		row := compare.Inspect(&a.Tools[0], &c.Tools[0], 1, true)
		row.Assess(rules.For("node"), false)
		if row.Severity() != "ERROR" {
			b.Fatal("missing comparison")
		}
	}
}

func TestConcurrentReadAndRefresh(t *testing.T) {
	_, s, ref := fixture(t)
	if err := s.Save(ref, false); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 30; j++ {
				r, err := s.Read()
				if err != nil || !r.valid() || r.Project != ref.Project {
					t.Errorf("invalid concurrent read: %v", err)
					return
				}
			}
		}()
	}
	for i := 0; i < 8; i++ {
		next := ref
		next.Time = ref.Time.Add(time.Duration(i) * time.Millisecond)
		next.Tools = append([]probe.Reading(nil), ref.Tools...)
		if err := s.Save(next, true); err != nil {
			t.Errorf("refresh failed: %v", err)
			break
		}
	}
	wg.Wait()
	last, err := s.Read()
	if err != nil || !last.Time.Equal(ref.Time.Add(7*time.Millisecond)) {
		t.Fatalf("last refresh was not persisted: %v", err)
	}
}
