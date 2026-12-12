package ds

import "slices"

// FilePurpose describes the semantic purpose of a file in the system.
type FilePurpose string

const (
	// FilePurposeFeedbackScreenshot marks a screenshot of the game a player
	// sent with feedback.
	FilePurposeFeedbackScreenshot FilePurpose = "feedback-screenshot"
	// FilePurposeFeedbackGameLog marks a match's game log, as JSON, a player
	// sent with feedback.
	FilePurposeFeedbackGameLog FilePurpose = "feedback-game-log"
)

var filePurposes = []FilePurpose{
	FilePurposeFeedbackScreenshot,
	FilePurposeFeedbackGameLog,
}

// uploadablePurposes are the purposes users upload files for themselves,
// through the files API. None for now: the files sent with feedback are
// stored with it, not uploaded on their own.
var uploadablePurposes = []FilePurpose{}

// Valid ...
func (p FilePurpose) Valid() bool {
	return slices.Contains(filePurposes, p)
}

// Uploadable reports whether users can upload a file for p through the
// files API.
func (p FilePurpose) Uploadable() bool {
	return slices.Contains(uploadablePurposes, p)
}
