package game

import (
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

func storyHasPuzzles(story Storyline) bool {
	for _, location := range story.Locations {
		if len(location.Puzzles) > 0 {
			return true
		}
	}
	return false
}

func savedPuzzles(progress map[puzzleKey]PuzzleProgress) []savedPuzzleProgress {
	result := make([]savedPuzzleProgress, 0, len(progress))
	for key, value := range progress {
		result = append(result, savedPuzzleProgress{LocationID: key.LocationID, PuzzleID: key.PuzzleID, PuzzleProgress: value})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].LocationID == result[j].LocationID {
			return result[i].PuzzleID < result[j].PuzzleID
		}
		return result[i].LocationID < result[j].LocationID
	})
	return result
}

func validateSavedPuzzles(story Storyline, saved []savedPuzzleProgress) (map[puzzleKey]PuzzleProgress, error) {
	result := make(map[puzzleKey]PuzzleProgress, len(saved))
	for _, entry := range saved {
		key := puzzleKey{entry.LocationID, entry.PuzzleID}
		puzzle, ok := findPuzzle(story.Locations[key.LocationID], key.PuzzleID)
		progress := entry.PuzzleProgress
		if !ok || progress.Attempts < 0 || progress.FailedAttempts < 0 ||
			progress.FailedAttempts > progress.Attempts || (puzzle.AttemptLimit > 0 && progress.Attempts > puzzle.AttemptLimit) ||
			(progress.Solved && progress.Attempts != progress.FailedAttempts+1) ||
			(!progress.Solved && progress.Attempts != progress.FailedAttempts) ||
			(progress.HintRevealed && puzzle.HintTrigger == "") ||
			(puzzle.HintTrigger == "after_attempts" && progress.HintRevealed != (progress.FailedAttempts >= puzzle.HintAfter)) {
			return nil, fmt.Errorf("invalid progress for puzzle %q in %q", key.PuzzleID, key.LocationID)
		}
		if _, exists := result[key]; exists {
			return nil, fmt.Errorf("duplicate progress for puzzle %q in %q", key.PuzzleID, key.LocationID)
		}
		result[key] = progress
	}
	return result, nil
}

type Puzzle struct {
	ID              string      `json:"id"`
	Prompt          string      `json:"prompt"`
	Choices         []string    `json:"choices,omitempty"`
	AcceptedAnswers []string    `json:"accepted_answers"`
	SuccessOutcome  string      `json:"success_outcome"`
	FailureOutcome  string      `json:"failure_outcome"`
	QuestFlag       string      `json:"quest_flag,omitempty"`
	JournalFact     string      `json:"journal_fact,omitempty"`
	EventID         string      `json:"event_id,omitempty"`
	AttemptLimit    int         `json:"attempt_limit,omitempty"`
	Hint            string      `json:"hint,omitempty"`
	HintTrigger     string      `json:"hint_trigger,omitempty"`
	HintAfter       int         `json:"hint_after,omitempty"`
	CloseAfter      int         `json:"close_after,omitempty"`
	CloseExit       *PuzzleExit `json:"close_exit,omitempty"`
}

type PuzzleExit struct {
	Location  string `json:"location"`
	Direction string `json:"direction"`
}

type puzzleKey struct {
	LocationID string
	PuzzleID   string
}

type PuzzleProgress struct {
	Attempts       int  `json:"attempts"`
	FailedAttempts int  `json:"failed_attempts,omitempty"`
	Solved         bool `json:"solved,omitempty"`
	HintRevealed   bool `json:"hint_revealed,omitempty"`
}

type PuzzleView struct {
	ID             string   `json:"id"`
	Prompt         string   `json:"prompt"`
	Choices        []string `json:"choices,omitempty"`
	Attempts       int      `json:"attempts"`
	AttemptLimit   int      `json:"attempt_limit,omitempty"`
	Solved         bool     `json:"solved,omitempty"`
	CanRequestHint bool     `json:"can_request_hint,omitempty"`
	Hint           string   `json:"hint,omitempty"`
}

func clonePuzzles(source []Puzzle) []Puzzle {
	result := append([]Puzzle(nil), source...)
	for i := range result {
		result[i].Choices = append([]string(nil), source[i].Choices...)
		result[i].AcceptedAnswers = append([]string(nil), source[i].AcceptedAnswers...)
		if source[i].CloseExit != nil {
			exit := *source[i].CloseExit
			result[i].CloseExit = &exit
		}
	}
	return result
}

func visiblePuzzles(location Location, progress map[puzzleKey]PuzzleProgress) []PuzzleView {
	var result []PuzzleView
	for _, puzzle := range location.Puzzles {
		state := progress[puzzleKey{location.ID, puzzle.ID}]
		view := PuzzleView{
			ID: puzzle.ID, Prompt: puzzle.Prompt, Choices: append([]string(nil), puzzle.Choices...),
			Attempts: state.Attempts, AttemptLimit: puzzle.AttemptLimit, Solved: state.Solved,
			CanRequestHint: puzzle.HintTrigger == "request" && !state.HintRevealed,
		}
		if state.HintRevealed {
			view.Hint = puzzle.Hint
		}
		result = append(result, view)
	}
	return result
}

func findPuzzle(location Location, id string) (Puzzle, bool) {
	for _, puzzle := range location.Puzzles {
		if puzzle.ID == id {
			return puzzle, true
		}
	}
	return Puzzle{}, false
}

func exitClosed(instance *gameInstance, locationID, direction string) bool {
	for key, progress := range instance.puzzleProgress {
		puzzle, ok := findPuzzle(instance.story.Locations[key.LocationID], key.PuzzleID)
		if ok && puzzle.CloseExit != nil && puzzle.CloseAfter > 0 && progress.FailedAttempts >= puzzle.CloseAfter &&
			puzzle.CloseExit.Location == locationID && puzzle.CloseExit.Direction == direction {
			return true
		}
	}
	return false
}

func (e *Engine) AnswerPuzzle(gameID, puzzleID, answer string, verbosity Verbosity) (ActionResult, error) {
	answer = strings.TrimSpace(answer)
	if strings.TrimSpace(puzzleID) != puzzleID || puzzleID == "" || answer == "" || len(answer) > 2048 || !utf8.ValidString(answer) {
		return ActionResult{}, fmt.Errorf("%w: puzzle ID and an answer of at most 2 KiB are required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "answer "+puzzleID+": "+answer, verbosity, true, func(instance *gameInstance) actionOutcome {
		location := instance.story.Locations[instance.locationID]
		puzzle, ok := findPuzzle(location, puzzleID)
		if !ok {
			return actionOutcome{status: ActionRejected, reasonCode: "puzzle_not_found", reason: "There is no such puzzle here.", suggestedCorrection: "Choose a puzzle in the current scene.", outcome: "No answer was submitted."}
		}
		key := puzzleKey{location.ID, puzzle.ID}
		progress := instance.puzzleProgress[key]
		if progress.Solved || (puzzle.AttemptLimit > 0 && progress.Attempts >= puzzle.AttemptLimit) {
			return actionOutcome{status: ActionRejected, reasonCode: "puzzle_unavailable", reason: "This puzzle is solved or has no attempts remaining.", suggestedCorrection: "Continue the story.", outcome: "No answer was submitted."}
		}
		if len(puzzle.Choices) > 0 && !matchesAnswer(puzzle.Choices, answer) {
			return actionOutcome{status: ActionRejected, reasonCode: "invalid_choice", reason: "That answer is not one of the available choices.", suggestedCorrection: "Choose a listed answer.", outcome: "No answer was submitted."}
		}
		progress.Attempts++
		correct := matchesAnswer(puzzle.AcceptedAnswers, answer)
		outcome := "Incorrect. " + puzzle.FailureOutcome
		var changes, events []string
		if correct {
			progress.Solved = true
			outcome = "Correct. " + puzzle.SuccessOutcome
			if puzzle.QuestFlag != "" {
				instance.questFlags[puzzle.QuestFlag] = true
				changes = append(changes, "quest_flag:"+puzzle.QuestFlag)
			}
			if puzzle.JournalFact != "" && !contains(instance.journal, puzzle.JournalFact) {
				instance.journal = append(instance.journal, puzzle.JournalFact)
				changes = append(changes, "journal:+"+puzzle.JournalFact)
			}
			if puzzle.EventID != "" {
				events = []string{puzzle.EventID}
			}
		} else {
			progress.FailedAttempts++
			if puzzle.HintTrigger == "after_attempts" && !progress.HintRevealed && progress.FailedAttempts >= puzzle.HintAfter {
				progress.HintRevealed = true
				outcome += " Hint: " + puzzle.Hint
			}
			if puzzle.CloseExit != nil && progress.FailedAttempts == puzzle.CloseAfter {
				outcome += " A path has permanently closed."
			}
		}
		instance.puzzleProgress[key] = progress
		instance.stateRevision++
		return actionOutcome{status: ActionApplied, outcome: outcome, changes: changes, eventIDs: events}
	})
}

func validatePuzzles(story Storyline, addIssue func(string, string, string)) {
	for locationID, location := range story.Locations {
		seen := make(map[string]bool)
		for i, puzzle := range location.Puzzles {
			path := fmt.Sprintf("story.locations[%q].puzzles[%d]", locationID, i)
			if puzzle.ID == "" || strings.TrimSpace(puzzle.ID) != puzzle.ID || len(puzzle.ID) > 64 || !utf8.ValidString(puzzle.ID) {
				addIssue(path+".id", "puzzle ID must be trimmed UTF-8 of at most 64 bytes", "provide a stable non-empty ID")
			} else if seen[puzzle.ID] {
				addIssue(path+".id", "puzzle ID is duplicated in this location", "use a unique ID")
			}
			seen[puzzle.ID] = true
			for field, text := range map[string]string{"prompt": puzzle.Prompt, "success_outcome": puzzle.SuccessOutcome, "failure_outcome": puzzle.FailureOutcome} {
				if strings.TrimSpace(text) == "" || len(text) > 2048 || !utf8.ValidString(text) {
					addIssue(path+"."+field, "text must be non-empty UTF-8 of at most 2 KiB", "provide a short description")
				}
			}
			if len(puzzle.AcceptedAnswers) == 0 || len(puzzle.AcceptedAnswers) > 100 || len(puzzle.Choices) > 100 {
				addIssue(path, "puzzle requires 1-100 answers and at most 100 choices", "provide accepted answers and optional choices")
			}
			for field, values := range map[string][]string{"accepted_answers": puzzle.AcceptedAnswers, "choices": puzzle.Choices} {
				for index, value := range values {
					if strings.TrimSpace(value) == "" || len(value) > 2048 || !utf8.ValidString(value) || matchesAnswer(values[:index], value) {
						addIssue(fmt.Sprintf("%s.%s[%d]", path, field, index), "answer must be unique non-empty UTF-8 of at most 2 KiB", "provide a distinct answer")
					}
				}
			}
			for _, answer := range puzzle.AcceptedAnswers {
				if len(puzzle.Choices) > 0 && !matchesAnswer(puzzle.Choices, answer) {
					addIssue(path+".accepted_answers", "accepted answer is not among the choices", "include each accepted answer in the choices")
				}
			}
			if puzzle.QuestFlag != "" {
				if _, exists := story.QuestFlags[puzzle.QuestFlag]; !exists {
					addIssue(path+".quest_flag", "quest flag is not declared", "declare the quest flag")
				}
			}
			if puzzle.AttemptLimit < 0 || puzzle.AttemptLimit > 10000 {
				addIssue(path+".attempt_limit", "attempt limit must be between 0 and 10000", "use zero for unlimited attempts")
			}
			if puzzle.JournalFact != "" && (strings.TrimSpace(puzzle.JournalFact) == "" || len(puzzle.JournalFact) > 2048 || !utf8.ValidString(puzzle.JournalFact)) {
				addIssue(path+".journal_fact", "journal fact must be non-empty UTF-8 of at most 2 KiB", "provide a short fact or omit it")
			}
			switch puzzle.HintTrigger {
			case "":
				if puzzle.Hint != "" || puzzle.HintAfter != 0 {
					addIssue(path+".hint_trigger", "hint text and threshold require a trigger", "choose a hint trigger or remove the hint")
				}
			case "request", "after_attempts":
				if strings.TrimSpace(puzzle.Hint) == "" || len(puzzle.Hint) > 2048 || !utf8.ValidString(puzzle.Hint) {
					addIssue(path+".hint", "hint must be non-empty UTF-8 of at most 2 KiB", "provide hint text")
				}
				if (puzzle.HintTrigger == "request" && puzzle.HintAfter != 0) || (puzzle.HintTrigger == "after_attempts" && (puzzle.HintAfter < 1 || puzzle.HintAfter > 10000)) {
					addIssue(path+".hint_after", "automatic hints require a failure threshold between 1 and 10000", "set the threshold only for automatic hints")
				}
				if puzzle.HintTrigger == "after_attempts" && puzzle.AttemptLimit > 0 && puzzle.HintAfter > puzzle.AttemptLimit {
					addIssue(path+".hint_after", "automatic hint cannot trigger after the attempt limit", "lower the hint threshold or raise the attempt limit")
				}
			default:
				addIssue(path+".hint_trigger", "unknown hint trigger", "use request or after_attempts")
			}
			if puzzle.CloseExit == nil && puzzle.CloseAfter != 0 {
				addIssue(path+".close_exit", "path closure requires an exit", "choose an exit or remove the threshold")
			} else if puzzle.CloseExit != nil {
				exit := puzzle.CloseExit
				if puzzle.CloseAfter < 1 || puzzle.CloseAfter > 10000 {
					addIssue(path+".close_after", "path closure requires a failure threshold between 1 and 10000", "provide a failure threshold")
				}
				if puzzle.AttemptLimit > 0 && puzzle.CloseAfter > puzzle.AttemptLimit {
					addIssue(path+".close_after", "path closure cannot trigger after the attempt limit", "lower the closure threshold or raise the attempt limit")
				}
				target, exists := story.Locations[exit.Location]
				if !exists || target.Exits[exit.Direction] == "" {
					addIssue(path+".close_exit", "path closure refers to a missing exit", "choose an existing location and exit direction")
				}
			}
		}
	}
}

func matchesAnswer(options []string, answer string) bool {
	for _, option := range options {
		if strings.EqualFold(strings.TrimSpace(option), strings.TrimSpace(answer)) {
			return true
		}
	}
	return false
}

func (e *Engine) RequestPuzzleHint(gameID, puzzleID string, verbosity Verbosity) (ActionResult, error) {
	if strings.TrimSpace(puzzleID) != puzzleID || puzzleID == "" {
		return ActionResult{}, fmt.Errorf("%w: puzzle ID is required", ErrInvalidCommand)
	}
	return e.runAction(gameID, "hint "+puzzleID, verbosity, true, func(instance *gameInstance) actionOutcome {
		location := instance.story.Locations[instance.locationID]
		puzzle, ok := findPuzzle(location, puzzleID)
		if !ok || puzzle.HintTrigger != "request" {
			return actionOutcome{status: ActionRejected, reasonCode: "hint_unavailable", reason: "No requested hint is available for this puzzle.", suggestedCorrection: "Continue without a hint.", outcome: "No hint was revealed."}
		}
		key := puzzleKey{location.ID, puzzle.ID}
		progress := instance.puzzleProgress[key]
		if !progress.HintRevealed {
			progress.HintRevealed = true
			instance.puzzleProgress[key] = progress
			instance.stateRevision++
		}
		return actionOutcome{status: ActionApplied, outcome: puzzle.Hint}
	})
}
