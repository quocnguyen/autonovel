// Package domain holds the persisted data shapes of an autonovel project.
// JSON field names match the original NovelForge TypeScript schema so that
// existing project files stay readable.
package domain

type WorkflowStep string

const (
	StepNovelMetadata         WorkflowStep = "novel_metadata"
	StepStoryBible            WorkflowStep = "story_bible"
	StepStyleGuide            WorkflowStep = "style_guide"
	StepArchitecture          WorkflowStep = "architecture"
	StepArchitectureExtension WorkflowStep = "architecture_extension"
	StepChapter               WorkflowStep = "chapter"
	StepMemoryCard            WorkflowStep = "memory_card"
	StepContinuityReview      WorkflowStep = "continuity_review"
	StepChapterReview         WorkflowStep = "chapter_review"
	StepChapterRevision       WorkflowStep = "chapter_revision"
	StepCrossChapterReview    WorkflowStep = "cross_chapter_review"
	StepNovelMetadataAmend    WorkflowStep = "novel_metadata_amend"
	StepStoryBibleAmend       WorkflowStep = "story_bible_amend"
	StepComplete              WorkflowStep = "complete"
)

type NovelLengthPreset string

const (
	LengthShort  NovelLengthPreset = "short"
	LengthMedium NovelLengthPreset = "medium"
	LengthLong   NovelLengthPreset = "long"
)

type ReviewStatus string

const (
	ReviewClean       ReviewStatus = "clean"
	ReviewIssuesFound ReviewStatus = "issues_found"
)

type Severity string

const (
	SeverityLow    Severity = "low"
	SeverityMedium Severity = "medium"
	SeverityHigh   Severity = "high"
)

type CheckStatus string

const (
	CheckPass CheckStatus = "pass"
	CheckFail CheckStatus = "fail"
)

type ChapterReviewIssue struct {
	Severity    Severity `json:"severity"`
	Category    string   `json:"category"`
	Description string   `json:"description"`
	Evidence    string   `json:"evidence"`
	Suggestion  string   `json:"suggestion"`
}

type AcceptanceCheck struct {
	Status   CheckStatus `json:"status"`
	Evidence string      `json:"evidence"`
}

type RequiredBeatsCheck struct {
	Status       CheckStatus `json:"status"`
	Evidence     string      `json:"evidence"`
	MissingBeats []string    `json:"missingBeats"`
}

type ChapterAcceptanceGate struct {
	RequiredBeats         RequiredBeatsCheck `json:"requiredBeats"`
	NarrativeProgress     AcceptanceCheck    `json:"narrativeProgress"`
	CharacterProgress     AcceptanceCheck    `json:"characterProgress"`
	ForeshadowProgress    AcceptanceCheck    `json:"foreshadowProgress"`
	StoryBibleConsistency AcceptanceCheck    `json:"storyBibleConsistency"`
	ProseRhythm           AcceptanceCheck    `json:"proseRhythm"`
	EndingHook            AcceptanceCheck    `json:"endingHook"`
	Repetition            AcceptanceCheck    `json:"repetition"`
}

type ChapterReview struct {
	ChapterNumber int                   `json:"chapterNumber"`
	Status        ReviewStatus          `json:"status"`
	Acceptance    ChapterAcceptanceGate `json:"acceptance"`
	Issues        []ChapterReviewIssue  `json:"issues"`
}

type Range struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type ContinuityIssue struct {
	Severity    Severity `json:"severity"`
	Description string   `json:"description"`
	Evidence    string   `json:"evidence"`
	Suggestion  string   `json:"suggestion"`
}

type ContinuityReview struct {
	Range  Range             `json:"range"`
	Status ReviewStatus      `json:"status"`
	Issues []ContinuityIssue `json:"issues"`
}

type CrossChapterIssue struct {
	Severity    Severity `json:"severity"`
	Chapters    []int    `json:"chapters"`
	Description string   `json:"description"`
	Evidence    string   `json:"evidence"`
	Suggestion  string   `json:"suggestion"`
}

type CrossChapterReview struct {
	Range  Range               `json:"range"`
	Status ReviewStatus        `json:"status"`
	Issues []CrossChapterIssue `json:"issues"`
}

type CoreCastMember struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Description string `json:"description"`
}

type NovelMetadata struct {
	Title    string           `json:"title"`
	Genre    string           `json:"genre"`
	Premise  string           `json:"premise"`
	Language string           `json:"language"`
	Style    string           `json:"style"`
	CoreCast []CoreCastMember `json:"coreCast"`
}

type ProseRhythm struct {
	SentenceRhythm  string   `json:"sentenceRhythm"`
	Paragraphing    string   `json:"paragraphing"`
	InteriorityMode string   `json:"interiorityMode"`
	EmphasisBudget  string   `json:"emphasisBudget"`
	AntiPatterns    []string `json:"antiPatterns"`
}

type StyleGuide struct {
	NarrativeVoice     string      `json:"narrativeVoice"`
	Pacing             string      `json:"pacing"`
	Diction            string      `json:"diction"`
	DialogueRules      []string    `json:"dialogueRules"`
	ProhibitedPatterns []string    `json:"prohibitedPatterns"`
	ProseRhythm        ProseRhythm `json:"proseRhythm"`
	SampleParagraph    string      `json:"sampleParagraph"`
	ConsistencyChecks  []string    `json:"consistencyChecks"`
}

type VolumeArchitecture struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Order   int    `json:"order"`
}

type VolumePacingBoard struct {
	VolumeID           string   `json:"volumeId"`
	Start              string   `json:"start"`
	Promise            string   `json:"promise"`
	KeyTurns           []string `json:"keyTurns"`
	Midpoint           string   `json:"midpoint"`
	Climax             string   `json:"climax"`
	Payoffs            []string `json:"payoffs"`
	LingeringMysteries []string `json:"lingeringMysteries"`
}

type ChapterArchitecture struct {
	ChapterNumber int      `json:"chapterNumber"`
	Title         string   `json:"title"`
	VolumeID      string   `json:"volumeId"`
	Summary       string   `json:"summary"`
	RequiredBeats []string `json:"requiredBeats"`
	TargetWords   *int     `json:"targetWords,omitempty"`
	RequireRecap  *bool    `json:"requireRecap,omitempty"`
	EndHookFocus  string   `json:"endHookFocus,omitempty"`
	POVCharacter  string   `json:"povCharacter,omitempty"`
}

type ArchitecturePayload struct {
	Full         string                `json:"full"`
	Volumes      []VolumeArchitecture  `json:"volumes"`
	VolumePacing []VolumePacingBoard   `json:"volumePacing,omitempty"`
	Chapters     []ChapterArchitecture `json:"chapters"`
}

type ArchitectureExtensionPayload struct {
	FullUpdate   string                `json:"fullUpdate,omitempty"`
	Volumes      []VolumeArchitecture  `json:"volumes,omitempty"`
	VolumePacing []VolumePacingBoard   `json:"volumePacing,omitempty"`
	Chapters     []ChapterArchitecture `json:"chapters"`
}

type ThreadActionKind string

const (
	ThreadPlant ThreadActionKind = "plant"
	ThreadBuild ThreadActionKind = "build"
	ThreadPay   ThreadActionKind = "pay"
	ThreadDrop  ThreadActionKind = "drop"
)

type ThreadAction struct {
	Kind        ThreadActionKind `json:"kind"`
	ThreadID    string           `json:"threadId,omitempty"`
	Description string           `json:"description"`
}

type ThreadStatus string

const (
	ThreadPlanted  ThreadStatus = "planted"
	ThreadBuilding ThreadStatus = "building"
	ThreadPaid     ThreadStatus = "paid"
	ThreadDropped  ThreadStatus = "dropped"
)

type Thread struct {
	ID              string       `json:"id"`
	Description     string       `json:"description"`
	Status          ThreadStatus `json:"status"`
	PlantedAt       int64        `json:"plantedAt"`
	LastTouchedAt   int64        `json:"lastTouchedAt"`
	PlannedPayoffAt *int64       `json:"plannedPayoffAt,omitempty"`
	PaidOffAt       *int64       `json:"paidOffAt,omitempty"`
	DroppedAt       *int64       `json:"droppedAt,omitempty"`
	Notes           string       `json:"notes,omitempty"`
}

type CharacterRelationship struct {
	Name    string `json:"name"`
	Dynamic string `json:"dynamic"`
}

type CharacterState struct {
	Name           string                  `json:"name"`
	Role           string                  `json:"role,omitempty"`
	Goal           string                  `json:"goal"`
	Belief         string                  `json:"belief"`
	Relationships  []CharacterRelationship `json:"relationships"`
	Abilities      []string                `json:"abilities"`
	Secrets        []string                `json:"secrets"`
	EmotionalState string                  `json:"emotionalState"`
	LastUpdatedAt  int64                   `json:"lastUpdatedAt"`
}

type CharacterStateUpdate struct {
	Name           string                  `json:"name"`
	Role           string                  `json:"role,omitempty"`
	Goal           string                  `json:"goal,omitempty"`
	Belief         string                  `json:"belief,omitempty"`
	Relationships  []CharacterRelationship `json:"relationships,omitempty"`
	Abilities      []string                `json:"abilities,omitempty"`
	Secrets        []string                `json:"secrets,omitempty"`
	EmotionalState string                  `json:"emotionalState,omitempty"`
}

type MemoryEntity struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	State string `json:"state"`
}

type MemoryFact struct {
	Subject   string `json:"subject"`
	Predicate string `json:"predicate"`
	Object    string `json:"object"`
}

type MemoryStateChange struct {
	Entity string `json:"entity"`
	Before string `json:"before"`
	After  string `json:"after"`
}

type MemoryCard struct {
	Summary          string                 `json:"summary"`
	KeyEvents        []string               `json:"keyEvents"`
	Entities         []MemoryEntity         `json:"entities"`
	Facts            []MemoryFact           `json:"facts"`
	StateChanges     []MemoryStateChange    `json:"stateChanges"`
	OpenThreads      []string               `json:"openThreads"`
	WordCount        *int                   `json:"wordCount,omitempty"`
	ThreadActions    []ThreadAction         `json:"threadActions,omitempty"`
	CharacterUpdates []CharacterStateUpdate `json:"characterUpdates,omitempty"`
}

type PendingActionMode string

const (
	ModeSideTrack PendingActionMode = "side_track"
	ModeGate      PendingActionMode = "gate"
)

type PendingAction struct {
	Step          WorkflowStep      `json:"step"`
	Mode          PendingActionMode `json:"mode,omitempty"`
	ChapterNumber int               `json:"chapterNumber,omitempty"`
	Range         *Range            `json:"range,omitempty"`
	Feedback      string            `json:"feedback,omitempty"`
}

// AgentState is the persisted workflow state of one project.
type AgentState struct {
	ProjectID            string            `json:"projectId"`
	ProjectPath          string            `json:"projectPath"`
	InitialPrompt        string            `json:"initialPrompt"`
	Language             string            `json:"language"`
	TargetChapters       int               `json:"targetChapters"`
	LengthPreset         NovelLengthPreset `json:"lengthPreset,omitempty"`
	PlannedTotalChapters int               `json:"plannedTotalChapters"`
	ChaptersPerRun       *int              `json:"chaptersPerRun,omitempty"`
	RunStartChapter      *int              `json:"runStartChapter,omitempty"`
	CurrentStep          WorkflowStep      `json:"currentStep"`
	CurrentChapter       int               `json:"currentChapter"`
	CompletedSteps       []WorkflowStep    `json:"completedSteps"`
	Files                map[string]string `json:"files"`
	PendingAction        *PendingAction    `json:"pendingAction,omitempty"`
	RevisionCounts       map[int]int       `json:"revisionCounts,omitempty"`
	ForceAdvanced        []int             `json:"forceAdvanced,omitempty"`
	CreatedAt            string            `json:"createdAt"`
	UpdatedAt            string            `json:"updatedAt"`
}

type ModelHint string

const (
	HintCheap    ModelHint = "cheap"
	HintStandard ModelHint = "standard"
	HintPremium  ModelHint = "premium"
)
