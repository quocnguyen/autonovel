package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/quocnguyen/autonovel/internal/domain"
)

// ---- threads.json ----------------------------------------------------------

type threadsBundle struct {
	Threads []domain.Thread `json:"threads"`
}

// LoadThreads reads threads.json; a missing or corrupt file yields no threads.
func LoadThreads(projectPath string) []domain.Thread {
	raw, err := os.ReadFile(filepath.Join(projectPath, "threads.json"))
	if err != nil {
		return nil
	}
	var b threadsBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil
	}
	return b.Threads
}

// SaveThreads writes threads.json.
func SaveThreads(projectPath string, threads []domain.Thread) error {
	if threads == nil {
		threads = []domain.Thread{}
	}
	return WriteJSON(filepath.Join(projectPath, "threads.json"), threadsBundle{Threads: threads})
}

// ---- characters.json -------------------------------------------------------

type charactersBundle struct {
	Characters []domain.CharacterState `json:"characters"`
}

// LoadCharacterStates reads characters.json; missing or corrupt yields none.
func LoadCharacterStates(projectPath string) []domain.CharacterState {
	raw, err := os.ReadFile(filepath.Join(projectPath, "characters.json"))
	if err != nil {
		return nil
	}
	var b charactersBundle
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil
	}
	return b.Characters
}

// SaveCharacterStates writes characters.json.
func SaveCharacterStates(projectPath string, chars []domain.CharacterState) error {
	if chars == nil {
		chars = []domain.CharacterState{}
	}
	return WriteJSON(filepath.Join(projectPath, "characters.json"), charactersBundle{Characters: chars})
}

// InitializeCharacterStates adds an entry for each core cast member not yet tracked.
func InitializeCharacterStates(projectPath string, cast []domain.CoreCastMember) error {
	existing := LoadCharacterStates(projectPath)
	seen := map[string]bool{}
	for _, c := range existing {
		seen[c.Name] = true
	}
	for _, m := range cast {
		if seen[m.Name] {
			continue
		}
		seen[m.Name] = true
		existing = append(existing, domain.CharacterState{
			Name:           m.Name,
			Role:           m.Role,
			Goal:           "Unconfirmed",
			Belief:         "Unconfirmed",
			Relationships:  []domain.CharacterRelationship{},
			Abilities:      []string{},
			Secrets:        []string{},
			EmotionalState: m.Description,
			LastUpdatedAt:  0,
		})
	}
	return SaveCharacterStates(projectPath, existing)
}

// ApplyCharacterUpdates merges per-chapter updates into characters.json.
func ApplyCharacterUpdates(projectPath string, chapter int, updates []domain.CharacterStateUpdate) ([]domain.CharacterState, error) {
	existing := LoadCharacterStates(projectPath)
	if len(updates) == 0 {
		return existing, nil
	}
	byName := map[string]domain.CharacterState{}
	for _, c := range existing {
		byName[c.Name] = c
	}
	for _, u := range updates {
		cur, ok := byName[u.Name]
		if !ok {
			cur = domain.CharacterState{
				Name:           u.Name,
				Role:           u.Role,
				Goal:           "Unconfirmed",
				Belief:         "Unconfirmed",
				Relationships:  []domain.CharacterRelationship{},
				Abilities:      []string{},
				Secrets:        []string{},
				EmotionalState: "Unconfirmed",
			}
		}
		cur.Role = pick(u.Role, cur.Role)
		cur.Goal = pick(u.Goal, cur.Goal)
		cur.Belief = pick(u.Belief, cur.Belief)
		if u.Relationships != nil {
			cur.Relationships = u.Relationships
		}
		if u.Abilities != nil {
			cur.Abilities = u.Abilities
		}
		if u.Secrets != nil {
			cur.Secrets = u.Secrets
		}
		cur.EmotionalState = pick(u.EmotionalState, cur.EmotionalState)
		cur.LastUpdatedAt = int64(chapter)
		byName[u.Name] = cur
	}
	next := make([]domain.CharacterState, 0, len(byName))
	for _, c := range byName {
		next = append(next, c)
	}
	sort.Slice(next, func(i, j int) bool { return next[i].Name < next[j].Name })
	return next, SaveCharacterStates(projectPath, next)
}

func pick(update, current string) string {
	if update != "" {
		return update
	}
	return current
}

// ---- novel.json ------------------------------------------------------------

// LoadNovelMetadata reads and validates novel.json.
func LoadNovelMetadata(projectPath string) (domain.NovelMetadata, error) {
	raw, err := os.ReadFile(filepath.Join(projectPath, "novel.json"))
	if err != nil {
		return domain.NovelMetadata{}, err
	}
	return domain.ParseNovelMetadata(string(raw))
}

// ---- story bible -----------------------------------------------------------

// ListStoryBibleVersions lists archived bible versions, sorted by name.
func ListStoryBibleVersions(projectPath string) []string {
	entries, err := os.ReadDir(filepath.Join(projectPath, "story-bible-versions"))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".md") {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// ErrNotFound is returned when a lookup by id finds nothing.
var ErrNotFound = errors.New("not found")

func notFound(kind, id string) error {
	return fmt.Errorf("%s not found: %s: %w", kind, id, ErrNotFound)
}
