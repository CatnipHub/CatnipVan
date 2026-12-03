package capability

import "testing"

func TestHas(t *testing.T) {
	s := MediaBasic()
	if !s.Has([]Cap{Text, Image}) {
		t.Fatal("expected media basic to have text+image")
	}
	if s.Has([]Cap{CanMute}) {
		t.Fatal("media basic should not have mute")
	}
}

func TestTextOnlyHonest(t *testing.T) {
	s := TextOnly()
	if s.Has([]Cap{Image}) {
		t.Fatal("text-only must not claim image")
	}
}
