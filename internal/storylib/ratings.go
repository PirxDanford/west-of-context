package storylib

import (
	"fmt"
	"strconv"
)

type AgeAssessment struct {
	System string `json:"system"`
	Level  string `json:"level"`
}

type AgeRatingLevel struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

type AgeRatingSystem struct {
	ID           string           `json:"id"`
	Label        string           `json:"label"`
	Levels       []AgeRatingLevel `json:"levels"`
	DefaultLevel string           `json:"default_level,omitempty"`
}

type AgeAssessmentSummary struct {
	System      string `json:"system"`
	Level       string `json:"level"`
	SystemLabel string `json:"system_label"`
	LevelLabel  string `json:"level_label"`
}

type ContentAdvisory struct {
	Status      string                 `json:"status"`
	Message     string                 `json:"message"`
	Assessments []AgeAssessmentSummary `json:"assessments,omitempty"`
}

func AgeRatingSystems() []AgeRatingSystem {
	custom := make([]AgeRatingLevel, 0, 121)
	for age := 0; age <= 120; age++ {
		custom = append(custom, AgeRatingLevel{Value: strconv.Itoa(age), Label: fmt.Sprintf("%d+", age)})
	}
	return []AgeRatingSystem{
		{ID: "custom", Label: "Custom minimum age", Levels: custom, DefaultLevel: "18"},
		{ID: "pegi", Label: "PEGI reference (Europe)", Levels: numberedLevels(3, 7, 12, 16, 18)},
		{ID: "esrb", Label: "ESRB reference (US and Canada)", Levels: []AgeRatingLevel{
			{Value: "E", Label: "Everyone"}, {Value: "E10+", Label: "Everyone 10+"},
			{Value: "T", Label: "Teen"}, {Value: "M", Label: "Mature 17+"},
			{Value: "AO", Label: "Adults Only 18+"},
		}},
		{ID: "classind", Label: "ClassInd reference (Brazil)", Levels: numberedLevels(0, 10, 12, 14, 16, 18)},
		{ID: "acb", Label: "Australian Classification reference", Levels: []AgeRatingLevel{
			{Value: "G", Label: "G"}, {Value: "PG", Label: "PG"},
			{Value: "M", Label: "M"}, {Value: "MA15+", Label: "MA 15+"},
			{Value: "R18+", Label: "R 18+"},
		}},
	}
}

func numberedLevels(ages ...int) []AgeRatingLevel {
	levels := make([]AgeRatingLevel, 0, len(ages))
	for _, age := range ages {
		levels = append(levels, AgeRatingLevel{Value: strconv.Itoa(age), Label: fmt.Sprintf("%d+", age)})
	}
	return levels
}

func validateAgeAssessments(assessments []AgeAssessment) []ValidationIssue {
	systems := AgeRatingSystems()
	if len(assessments) > len(systems) {
		return []ValidationIssue{{Path: "manifest.age_assessments", Message: "too many age assessments", SuggestedFix: "provide at most one assessment per reference system"}}
	}
	var issues []ValidationIssue
	seen := make(map[string]bool)
	for i, assessment := range assessments {
		path := fmt.Sprintf("manifest.age_assessments[%d]", i)
		if seen[assessment.System] {
			issues = append(issues, ValidationIssue{Path: path + ".system", Message: "each age reference may be used only once", SuggestedFix: "remove the duplicate assessment"})
		}
		seen[assessment.System] = true
		foundSystem, foundLevel := false, false
		for _, system := range systems {
			if assessment.System == system.ID {
				foundSystem = true
				for _, level := range system.Levels {
					if assessment.Level == level.Value {
						foundLevel = true
						break
					}
				}
				break
			}
		}
		if !foundSystem {
			issues = append(issues, ValidationIssue{Path: path + ".system", Message: "unknown age reference system", SuggestedFix: "choose a supported reference system"})
		} else if !foundLevel {
			issues = append(issues, ValidationIssue{Path: path + ".level", Message: "invalid age assessment for this reference system", SuggestedFix: "choose a listed level"})
		}
	}
	return issues
}

func contentAdvisory(assessments []AgeAssessment) ContentAdvisory {
	if len(assessments) == 0 {
		return ContentAdvisory{Status: "unrated", Message: "Unrated - treat as mature."}
	}
	advisory := ContentAdvisory{
		Status:  "author_assessed",
		Message: "Author assessments, not official ratings. Unassessed systems: treat as mature.",
	}
	for _, assessment := range assessments {
		for _, system := range AgeRatingSystems() {
			if system.ID == assessment.System {
				for _, level := range system.Levels {
					if level.Value == assessment.Level {
						advisory.Assessments = append(advisory.Assessments, AgeAssessmentSummary{
							System: system.ID, Level: level.Value, SystemLabel: system.Label, LevelLabel: level.Label,
						})
					}
				}
			}
		}
	}
	return advisory
}

func UnratedContentAdvisory() ContentAdvisory {
	return contentAdvisory(nil)
}
