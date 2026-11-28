package art

import (
	"image"
	"image/color"
	"testing"
)

// shade is a colour of its own for every n.
func shade(n int) RGB { return RGB{uint8(n), uint8(n >> 8), 200} }

func TestPackKeepsEveryColour(t *testing.T) {
	for _, colours := range []int{1, 256, 257, Cells} {
		var base [Cells]RGB
		for i := range base {
			base[i] = shade(i % colours)
		}
		a := pack(base, [Cells]uint8{}, [Cells]RGB{})
		if len(a.Palette) != colours {
			t.Fatalf("%d colours: palette of %d", colours, len(a.Palette))
		}
		if wide := a.PixHi != nil; wide != (colours > 256) || wide != (a.DotHi != nil) {
			t.Fatalf("%d colours: high planes %v", colours, wide)
		}
		for i, want := range base {
			if got := a.Base(i%Grid, i/Grid); got != want {
				t.Fatalf("%d colours: pixel %d is %v, want %v", colours, i, got, want)
			}
		}
	}
}

func TestPackWideDots(t *testing.T) {
	var base, dots [Cells]RGB
	var tex [Cells]uint8
	for i := range base {
		base[i], dots[i], tex[i] = shade(i), shade(Cells+i), Dotted
	}
	a := pack(base, tex, dots)
	if len(a.Palette) != 2*Cells {
		t.Fatalf("palette of %d, want %d", len(a.Palette), 2*Cells)
	}
	for i := range base {
		if flags, dot := a.Texel(i%Grid, i/Grid); flags != Dotted || dot != dots[i] {
			t.Fatalf("pixel %d: texture %d in %v, want %v", i, flags, dot, dots[i])
		}
	}
}

// An Echo as eight of them come: flat art pixels of many colours with a 1 px seam of another
// colour along the left and top edge of each.
func TestFromFlatImageIgnoresSeams(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, Size, Size))
	for y := 0; y < Size; y++ {
		for x := 0; x < Size; x++ {
			c := shade(y/Block*Grid + x/Block)
			if x%Block == 0 || y%Block == 0 {
				c = RGB{255 - c[0], 90, 20}
			}
			img.SetNRGBA(x, y, color.NRGBA{c[0], c[1], c[2], 255})
		}
	}
	a, _, err := FromFlatImage(img)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Palette) != Cells {
		t.Errorf("palette of %d, want %d", len(a.Palette), Cells)
	}
	for i := 0; i < Cells; i++ {
		if got := a.Base(i%Grid, i/Grid); got != shade(i) {
			t.Fatalf("pixel %d is %v, want %v", i, got, shade(i))
		}
		if a.Tex[i] != 0 {
			t.Fatalf("pixel %d is textured", i)
		}
	}
	textured, _, err := FromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	dotted := 0
	for _, f := range textured.Tex {
		if f&Dotted != 0 {
			dotted++
		}
	}
	if dotted == 0 {
		t.Error("FromImage takes no seam for dots: this image no longer shows why Echoes are decoded flat")
	}
}
