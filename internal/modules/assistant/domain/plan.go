package domain

import "time"

// Caps of the plan (phase PG, ADR-0042).

// LimitReplyEvery bounds the booking link a customer gets when the plan's messages ran out.
const LimitReplyEvery = 24 * time.Hour

// AudioBlockSeconds is the block of a voice note that counts as one message (each started block).
const AudioBlockSeconds = 30

// MessageUnits is how many messages of the plan a customer message uses: one, or one per started
// 30 seconds of a voice note.
func MessageUnits(m Message) int {
	if m.Kind != KindAudio || m.AudioSeconds <= AudioBlockSeconds {
		return 1
	}
	return (m.AudioSeconds + AudioBlockSeconds - 1) / AudioBlockSeconds
}

// LimitReply is what a customer gets instead of an answer when the plan's messages ran out: the
// business's booking page, or the way to a person.
func LimitReply(b Business) Reply {
	text := "Por ahora no puedo responderte por aquí 🙏."
	if b.PublicURL != "" {
		text += " Puedes ver los servicios y agendar tu cita en línea: " + b.PublicURL
	}
	return Reply{Kind: KindText, Text: text + "\n\nSi necesitas a alguien del equipo, escribe *HUMANO*."}
}
