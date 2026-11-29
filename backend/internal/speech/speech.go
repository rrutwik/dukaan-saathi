// Package speech turns recorded audio into text and reply text into audio.
// Providers sit behind two small interfaces, so another one is a new type,
// not a change to the command flow.
package speech

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"hackos/internal/model"
)

const (
	// requestTimeout bounds one provider call; a reply must come in seconds.
	requestTimeout = 20 * time.Second
	// errorBodyBytes is how much of a provider error body is kept.
	errorBodyBytes = 512
	// maxRetryAfter caps the wait shown to the user from a Retry-After header.
	maxRetryAfter = time.Minute
)

// Audio is one recorded clip.
type Audio struct {
	Data        []byte
	ContentType string // as recorded by the browser, e.g. audio/webm;codecs=opus
}

// Clip is spoken audio to play back.
type Clip struct {
	Data        []byte
	ContentType string
}

// Transcriber turns a clip into the words said. hints are product names
// that help recognition.
type Transcriber interface {
	Transcribe(ctx context.Context, a Audio, hints []string) (string, error)
}

// Speaker turns reply text into audio.
type Speaker interface {
	Speak(ctx context.Context, text string, lang model.Lang) (Clip, error)
}

var (
	// ErrKeyNotSet means no provider key is configured.
	ErrKeyNotSet = errors.New("speech api key not set")
	// ErrBadKey means the provider rejected the key.
	ErrBadKey = errors.New("speech api key rejected")
	// ErrBusy means the provider is rate limiting or unavailable; the
	// returned error is a *BusyError.
	ErrBusy = errors.New("speech provider busy")
	// ErrNothingHeard means the clip had no words in it.
	ErrNothingHeard = errors.New("nothing heard")
)

// BusyError is a retryable provider failure.
type BusyError struct {
	RetryAfter time.Duration // 0 when the provider gave no hint
	Cause      string
}

func (e *BusyError) Error() string { return "speech provider busy: " + e.Cause }

// Is makes errors.Is(err, ErrBusy) true.
func (e *BusyError) Is(target error) bool { return target == ErrBusy }

// Chain tries each transcriber in order and moves to the next when one has
// no key, a bad key or is busy. It returns the most useful error if all fail.
type Chain []Transcriber

// Transcribe implements Transcriber.
func (c Chain) Transcribe(ctx context.Context, a Audio, hints []string) (string, error) {
	last := ErrKeyNotSet
	for _, t := range c {
		text, err := t.Transcribe(ctx, a, hints)
		switch {
		case err == nil:
			return text, nil
		case errors.Is(err, ErrKeyNotSet):
			continue
		case errors.Is(err, ErrBadKey), errors.Is(err, ErrBusy):
			last = err
			continue
		}
		return "", err
	}
	return "", last
}

// NoSpeaker is used when no speech provider has a key; the browser speaks.
type NoSpeaker struct{}

// Speak always reports that the key is not set.
func (NoSpeaker) Speak(context.Context, string, model.Lang) (Clip, error) {
	return Clip{}, ErrKeyNotSet
}

// retryAfter reads a Retry-After header given in seconds, capped.
func retryAfter(header string) time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(header))
	if err != nil || secs <= 0 {
		return 0
	}
	return min(time.Duration(secs)*time.Second, maxRetryAfter)
}

// fileName gives a clip a name with the right extension; providers use it
// to tell the format.
func fileName(contentType string) string {
	switch {
	case strings.Contains(contentType, "webm"):
		return "clip.webm"
	case strings.Contains(contentType, "ogg"):
		return "clip.ogg"
	case strings.Contains(contentType, "mp4"), strings.Contains(contentType, "m4a"), strings.Contains(contentType, "aac"):
		return "clip.m4a"
	case strings.Contains(contentType, "mpeg"), strings.Contains(contentType, "mp3"):
		return "clip.mp3"
	case strings.Contains(contentType, "wav"):
		return "clip.wav"
	}
	return "clip.webm"
}
