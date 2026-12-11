package ds

import "slices"

// FilePurpose describes the semantic purpose of a file in the system.
type FilePurpose string

const (
	// FilePurposeBookCover marks a file used as a book cover image.
	FilePurposeBookCover FilePurpose = "book-cover"
	// FilePurposeFeedbackScreenshot marks a screenshot of the game a player
	// sent with feedback.
	FilePurposeFeedbackScreenshot FilePurpose = "feedback-screenshot"
	// FilePurposeFeedbackGameLog marks a match's game log, as JSON, a player
	// sent with feedback.
	FilePurposeFeedbackGameLog FilePurpose = "feedback-game-log"
)

var filePurposes = []FilePurpose{
	FilePurposeBookCover,
	FilePurposeFeedbackScreenshot,
	FilePurposeFeedbackGameLog,
}

// Valid ...
func (p FilePurpose) Valid() bool {
	return slices.Contains(filePurposes, p)
}
