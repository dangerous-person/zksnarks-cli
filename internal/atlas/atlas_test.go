package atlas

import (
	"bytes"
	"reflect"
	"testing"

	"github.com/dangerous-person/zksnarks-cli/internal/art"
)

// picture is art of the given number of colours; over 256 it carries the high planes.
func picture(colours int) art.Art {
	a := art.Art{Pix: make([]uint8, art.Cells), Tex: make([]uint8, art.Cells), Dot: make([]uint8, art.Cells)}
	for i := range colours {
		a.Palette = append(a.Palette, art.RGB{uint8(i), uint8(i >> 8), 7})
	}
	if colours > 256 {
		a.PixHi, a.DotHi = make([]uint8, art.Cells), make([]uint8, art.Cells)
	}
	for i := range a.Pix {
		p, d := i%colours, (i*7)%colours
		a.Pix[i], a.Dot[i], a.Tex[i] = uint8(p), uint8(d), uint8(i%2)
		if colours > 256 {
			a.PixHi[i], a.DotHi[i] = uint8(p>>8), uint8(d>>8)
		}
	}
	return a
}

func TestRoundTrip(t *testing.T) {
	want := &Atlas{
		Meta: Meta{Format: Format, Minted: 3, Apparitions: []Apparition{
			{Slot: 1, Token: 1, Name: "Apparition 01"},
			{Slot: 27, Echo: 1, Token: 2, Name: "Echo #1"},
		}},
		Tokens: []Token{
			{ID: 1, Apparition: 1, Art: picture(256)},
			{ID: 2, Apparition: 27, Echo: 1, Art: picture(320)},
			{ID: 3, Purged: true, PurgedFor: 27, Art: picture(1)},
		},
	}
	var buf bytes.Buffer
	if err := Encode(&buf, want); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Meta, want.Meta) {
		t.Errorf("meta: %+v, want %+v", got.Meta, want.Meta)
	}
	if len(got.Tokens) != len(want.Tokens) {
		t.Fatalf("%d tokens, want %d", len(got.Tokens), len(want.Tokens))
	}
	for i, w := range want.Tokens {
		g := got.Tokens[i]
		if g.ID != w.ID || g.Apparition != w.Apparition || g.Echo != w.Echo || g.PurgedFor != w.PurgedFor {
			t.Errorf("token %d: %+v", w.ID, g)
		}
		if (g.Art.PixHi != nil) != (w.Art.PixHi != nil) || (g.Art.DotHi != nil) != (w.Art.DotHi != nil) {
			t.Fatalf("token %d: high planes do not match", w.ID)
		}
		for p := 0; p < art.Cells; p++ {
			x, y := p%art.Grid, p/art.Grid
			gf, gd := g.Art.Texel(x, y)
			wf, wd := w.Art.Texel(x, y)
			if g.Art.Base(x, y) != w.Art.Base(x, y) || gf != wf || gd != wd {
				t.Fatalf("token %d: pixel %d does not round-trip", w.ID, p)
			}
		}
	}
}

func TestEncodeRefusesHalfWideArt(t *testing.T) {
	a := picture(320)
	a.DotHi = nil
	if err := Encode(&bytes.Buffer{}, &Atlas{Tokens: []Token{{ID: 1, Art: a}}}); err == nil {
		t.Error("art of 320 colours without its high dot plane was encoded")
	}
}
