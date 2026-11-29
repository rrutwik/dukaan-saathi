package intent

import (
	"context"

	"hackos/internal/model"
	"hackos/internal/speech"
)

// VoiceParser turns a recorded command into the words heard and an Intent.
// The confirmation rules need a transcript that is separate from the
// model's decision, so today this is speech-to-text followed by the text
// Parser. An audio-in model can implement it directly later.
//
// transcript is returned whenever something was heard, even if parsing
// then failed, so the user can see what was understood.
type VoiceParser interface {
	ParseVoice(ctx context.Context, a speech.Audio, hints []string, today model.Date) (transcript string, in Intent, err error)
}

// Pipeline is speech-to-text, then the text Parser. Errors from the first
// stage are speech errors and from the second are this package's errors,
// so callers can tell "voice key not set" from "LLM key not set".
type Pipeline struct {
	STT  speech.Transcriber
	Text Parser
}

// ParseVoice implements VoiceParser.
func (p Pipeline) ParseVoice(ctx context.Context, a speech.Audio, hints []string,
	today model.Date) (string, Intent, error) {
	transcript, err := p.STT.Transcribe(ctx, a, hints)
	if err != nil {
		return "", Intent{}, err
	}
	in, err := p.Text.Parse(ctx, transcript, today)
	return transcript, in, err
}
