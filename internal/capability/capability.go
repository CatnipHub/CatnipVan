package capability

// Cap is a session-scoped capability key.
type Cap string

const (
	Text         Cap = "text"
	Image        Cap = "image"
	Video        Cap = "video"
	Audio        Cap = "audio"
	File         Cap = "file"
	Forward      Cap = "forward"
	JSON         Cap = "json"
	Markdown     Cap = "markdown"
	Button       Cap = "button"
	At           Cap = "at"
	Reply        Cap = "reply"
	Face         Cap = "face"
	CanMute      Cap = "canMuteMember"
	CanKick      Cap = "canKickMember"
	IsGroupOwner Cap = "isGroupOwner"
	IsGroupAdmin Cap = "isGroupAdmin"
)

// Set is a session capability map.
type Set map[Cap]bool

func (s Set) Has(need []Cap) bool {
	if len(need) == 0 {
		return true
	}
	for _, c := range need {
		if !s[c] {
			return false
		}
	}
	return true
}

func (s Set) Clone() Set {
	out := make(Set, len(s))
	for k, v := range s {
		out[k] = v
	}
	return out
}

func Merge(lists ...Set) Set {
	out := Set{}
	for _, l := range lists {
		for k, v := range l {
			out[k] = v
		}
	}
	return out
}

// TextOnly is the honest baseline for constrained channels.
func TextOnly() Set {
	return Set{Text: true}
}

// MediaBasic covers common chat bots without admin powers.
func MediaBasic() Set {
	return Set{
		Text: true, Image: true, Video: true, Audio: true,
		File: true, At: true, Reply: true, Face: true,
	}
}

// GroupAdmin extends MediaBasic with moderation.
func GroupAdmin() Set {
	return Merge(MediaBasic(), Set{CanMute: true, CanKick: true, IsGroupAdmin: true})
}
