package store

import (
	"crypto/rand"
	"encoding/hex"
	"strings"

	"github.com/quocnguyen/autonovel/internal/domain"
)

func newThreadID(used map[string]bool) string {
	for {
		b := make([]byte, 3)
		_, _ = rand.Read(b)
		id := "t_" + hex.EncodeToString(b)
		if !used[id] {
			return id
		}
	}
}

func findThreadByDescription(threads []domain.Thread, description string) *domain.Thread {
	target := strings.TrimSpace(description)
	for i := range threads {
		if strings.TrimSpace(threads[i].Description) == target {
			return &threads[i]
		}
	}
	return nil
}

// ApplyThreadActions applies a memory card's threadActions for one chapter.
// Unknown ids for build/pay/drop create a placeholder thread so intent is kept.
func ApplyThreadActions(existing []domain.Thread, chapter int64, actions []domain.ThreadAction) []domain.Thread {
	if len(actions) == 0 {
		return existing
	}
	next := make([]domain.Thread, len(existing))
	copy(next, existing)
	used := map[string]bool{}
	for _, t := range next {
		used[t.ID] = true
	}
	indexByID := func(id string) int {
		for i := range next {
			if next[i].ID == id {
				return i
			}
		}
		return -1
	}

	for _, a := range actions {
		if a.Kind == domain.ThreadPlant {
			if dup := findThreadByDescription(next, a.Description); dup != nil {
				if dup.LastTouchedAt < chapter {
					dup.LastTouchedAt = chapter
				}
				continue
			}
			id := a.ThreadID
			if id == "" || used[id] {
				id = newThreadID(used)
			}
			used[id] = true
			next = append(next, domain.Thread{
				ID:            id,
				Description:   strings.TrimSpace(a.Description),
				Status:        domain.ThreadPlanted,
				PlantedAt:     chapter,
				LastTouchedAt: chapter,
			})
			continue
		}

		idx := -1
		if a.ThreadID != "" {
			idx = indexByID(a.ThreadID)
		}
		if idx < 0 {
			if t := findThreadByDescription(next, a.Description); t != nil {
				for i := range next {
					if &next[i] == t {
						idx = i
					}
				}
			}
		}
		if idx < 0 {
			id := newThreadID(used)
			used[id] = true
			next = append(next, domain.Thread{
				ID:            id,
				Description:   strings.TrimSpace(a.Description),
				Status:        domain.ThreadPlanted,
				PlantedAt:     chapter,
				LastTouchedAt: chapter,
				Notes:         "Auto-created from a " + string(a.Kind) + " action without a known threadId.",
			})
			idx = len(next) - 1
		}

		target := &next[idx]
		target.LastTouchedAt = chapter
		switch a.Kind {
		case domain.ThreadBuild:
			target.Status = domain.ThreadBuilding
		case domain.ThreadPay:
			target.Status = domain.ThreadPaid
			target.PaidOffAt = &chapter
		case domain.ThreadDrop:
			target.Status = domain.ThreadDropped
			target.DroppedAt = &chapter
		}
	}
	return next
}

// ActiveThreads returns threads still planted or building.
func ActiveThreads(threads []domain.Thread) []domain.Thread {
	var out []domain.Thread
	for _, t := range threads {
		if t.Status == domain.ThreadPlanted || t.Status == domain.ThreadBuilding {
			out = append(out, t)
		}
	}
	return out
}

// IngestMemoryCardThreads applies threadActions and persists the result.
func IngestMemoryCardThreads(projectPath string, chapter int64, actions []domain.ThreadAction) ([]domain.Thread, error) {
	existing := LoadThreads(projectPath)
	if len(actions) == 0 {
		return existing, nil
	}
	next := ApplyThreadActions(existing, chapter, actions)
	return next, SaveThreads(projectPath, next)
}

// ThreadPatch carries optional updates; nil pointers mean "leave unchanged",
// and the *Clear flags delete the field.
type ThreadPatch struct {
	Status               *domain.ThreadStatus
	Description          *string
	PlannedPayoffAt      *int64
	PaidOffAt            *int64
	DroppedAt            *int64
	Notes                *string
	ClearPlannedPayoffAt bool
	ClearPaidOffAt       bool
	ClearDroppedAt       bool
	ClearNotes           bool
}

// UpdateThread applies a patch to one thread and saves.
func UpdateThread(projectPath, id string, p ThreadPatch) (domain.Thread, error) {
	threads := LoadThreads(projectPath)
	for i := range threads {
		if threads[i].ID != id {
			continue
		}
		t := &threads[i]
		if p.Status != nil {
			t.Status = *p.Status
		}
		if p.Description != nil && *p.Description != "" {
			t.Description = strings.TrimSpace(*p.Description)
		}
		if p.ClearPlannedPayoffAt {
			t.PlannedPayoffAt = nil
		} else if p.PlannedPayoffAt != nil {
			v := *p.PlannedPayoffAt
			t.PlannedPayoffAt = &v
		}
		if p.ClearPaidOffAt {
			t.PaidOffAt = nil
		} else if p.PaidOffAt != nil {
			v := *p.PaidOffAt
			t.PaidOffAt = &v
		}
		if p.ClearDroppedAt {
			t.DroppedAt = nil
		} else if p.DroppedAt != nil {
			v := *p.DroppedAt
			t.DroppedAt = &v
		}
		if p.ClearNotes {
			t.Notes = ""
		} else if p.Notes != nil {
			t.Notes = *p.Notes
		}
		if err := SaveThreads(projectPath, threads); err != nil {
			return domain.Thread{}, err
		}
		return *t, nil
	}
	return domain.Thread{}, notFound("thread", id)
}
