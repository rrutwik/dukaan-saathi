package api

import (
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"hackos/internal/model"
	"hackos/internal/shop"
	"hackos/internal/speech"
)

const (
	// maxVoiceBytes bounds one clip. 15 seconds of browser audio is far
	// smaller; nginx caps request bodies at 2 MB too.
	maxVoiceBytes = 2 << 20
	// voiceField is the multipart field holding the clip.
	voiceField = "audio"
	// earlierSaidField and earlierReplyField carry the previous exchange, for follow-ups.
	earlierSaidField  = "earlier_said"
	earlierReplyField = "earlier_reply"
	// maxSpeakRunes bounds a spoken reply, so the endpoint can't be used to
	// read out long text on the shop's credits.
	maxSpeakRunes = 600
)

// voice takes a recorded command as multipart/form-data and answers it
// like a typed one, with the transcript.
func (a *API) voice(w http.ResponseWriter, r *http.Request) {
	role, ok := readRole(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxVoiceBytes)
	file, header, err := r.FormFile(voiceField)
	if err != nil {
		writeError(w, http.StatusBadRequest, "bad voice upload")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "bad voice upload")
		return
	}
	contentType := header.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "audio/") && !strings.HasPrefix(contentType, "video/") {
		// Safari labels its MP4 recordings video/mp4 at times.
		writeError(w, http.StatusBadRequest, "not audio")
		return
	}

	earlier := toExchange(r.FormValue(earlierSaidField), r.FormValue(earlierReplyField))
	out, err := a.commands.RunVoice(r.Context(), shop.FromContext(r.Context()), role,
		speech.Audio{Data: data, ContentType: contentType}, earlier)
	if err != nil {
		a.internal(w, "run voice", err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

type speakRequest struct {
	Text string     `json:"text"`
	Lang model.Lang `json:"lang"`
}

// speak returns a reply as audio, or 204 No Content when the browser's own
// voice should be used (no key, today's cap reached, provider failed).
func (a *API) speak(w http.ResponseWriter, r *http.Request) {
	var req speakRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	lang, err := model.ParseLang(string(req.Lang))
	text := strings.TrimSpace(req.Text)
	if err != nil || text == "" || utf8.RuneCountInString(text) > maxSpeakRunes {
		writeError(w, http.StatusBadRequest, "bad speak request")
		return
	}
	clip, ok, err := a.commands.Speak(r.Context(), shop.FromContext(r.Context()), text, lang)
	if err != nil {
		a.internal(w, "speak", err)
		return
	}
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", clip.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	w.Write(clip.Data)
}
