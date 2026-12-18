package domain

// TranscriptState is how the transcription of a voice note went (BOT2a, assistant-plan.md §7).
type TranscriptState string

// Transcription states.
const (
	TranscriptPending  TranscriptState = "PENDING"  // waiting for the worker
	TranscriptDone     TranscriptState = "DONE"     // Body is the transcript
	TranscriptDoubtful TranscriptState = "DOUBTFUL" // Body is the transcript, with low confidence
	TranscriptTooLong  TranscriptState = "TOO_LONG" // longer than MaxAudioSeconds: not transcribed
	TranscriptLimit    TranscriptState = "LIMIT"    // over MaxAudiosPerHour: not transcribed
	TranscriptFailed   TranscriptState = "FAILED"   // could not be downloaded or heard
	TranscriptSkipped  TranscriptState = "SKIPPED"  // no transcription (assistant or number off)
)

// Limits of the voice notes (decision 8 and plan §9).
const (
	MaxAudioSeconds  = 120
	MaxAudiosPerHour = 10
)

// MaxMediaRef bounds the reference of a voice note kept until it is transcribed (bytes of JSON).
const MaxMediaRef = 8192

// Heard reports whether the voice note has a transcript.
func (s TranscriptState) Heard() bool { return s == TranscriptDone || s == TranscriptDoubtful }

// AudioReply is the answer to a voice note without a transcript.
func AudioReply(s TranscriptState) Reply {
	text := "Por ahora no puedo escuchar notas de voz. ¿Me lo escribes, por favor?"
	switch s {
	case TranscriptTooLong:
		text = "Tu nota de voz dura más de 2 minutos y no alcanzo a escucharla. ¿Me envías una más corta o me lo escribes?"
	case TranscriptLimit:
		text = "Recibí muchas notas de voz en la última hora. ¿Me escribes tu mensaje, por favor?"
	case TranscriptFailed:
		text = "No pude escuchar bien tu nota de voz. ¿Me la envías de nuevo o me lo escribes?"
	default: // SKIPPED or PENDING: no transcription
	}
	return Reply{Kind: KindText, Text: text}
}
