package launcher

import (
	"fmt"
	"testing"
	"time"

	"workflow-orchestrator/internal/desktop"
	"workflow-orchestrator/internal/store"
)

// generateEntries creates n fake app entries for benchmarking.
func generateEntries(n int) []desktop.Entry {
	entries := make([]desktop.Entry, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("App %d", i)
		entries[i] = desktop.Entry{
			ID:       fmt.Sprintf("app-%d.desktop", i),
			Name:     name,
			Exec:     fmt.Sprintf("app%d", i),
			Keywords: []string{"keyword"},
			NameLower: fmt.Sprintf("app %d", i),
		}
	}
	return entries
}

// BenchmarkRowsTyping simulates typing a query character by character.
func BenchmarkRowsTyping(b *testing.B) {
	entries := generateEntries(300)
	s := store.Memory()
	// Seed launch history for some apps
	now := time.Now()
	for i := 0; i < 50; i++ {
		_ = s.RecordLaunch(fmt.Sprintf("app-%d.desktop", i), now.Add(-time.Duration(i)*time.Hour))
	}
	m := Model{Entries: entries, Store: s}

	query := "firefox"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Rows(TabSearch, "", query)
	}
}

// BenchmarkRowsEmptyQuery simulates opening the app list with no query.
func BenchmarkRowsEmptyQuery(b *testing.B) {
	entries := generateEntries(300)
	s := store.Memory()
	// Seed launch history for some apps
	now := time.Now()
	for i := 0; i < 50; i++ {
		_ = s.RecordLaunch(fmt.Sprintf("app-%d.desktop", i), now.Add(-time.Duration(i)*time.Hour))
	}
	m := Model{Entries: entries, Store: s}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Rows(TabSearch, "", "")
	}
}

// BenchmarkMostUsedFirst measures the sorting cost directly.
func BenchmarkMostUsedFirst(b *testing.B) {
	entries := generateEntries(300)
	s := store.Memory()
	now := time.Now()
	for i := 0; i < 50; i++ {
		_ = s.RecordLaunch(fmt.Sprintf("app-%d.desktop", i), now.Add(-time.Duration(i)*time.Hour))
	}

	// Compute frecencies once (the new fast way)
	allIDs := make([]string, len(entries))
	for i, e := range entries {
		allIDs[i] = e.ID
	}
	frecencies := s.Frecencies(allIDs, now)

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		mostUsedFirst(entries, frecencies)
	}
}