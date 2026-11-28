// Package atlas holds the whole collection: metadata and artwork for all 10,000 tokens,
// baked by cmd/bake and embedded in the binary. It is the only source of art, so the
// app never makes a request about an individual token to draw it.
package atlas

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/dangerous-person/zksnarks-cli/internal/art"
)

// Format is the version of the binary layout.
const Format = 2

var magic = [4]byte{'S', 'N', 'K', 'T'}

// TraitNames lists the traits in display order; Token.Traits follows it.
var TraitNames = [6]string{"Lineage", "Skin", "Eyes", "Head", "Accessory", "Background"}

// Token is one zkSNARK as of the snapshot the atlas was baked from. Market fields are only a
// fallback for when the live market data cannot be fetched.
type Token struct {
	ID         int       `json:"id"`
	Img        string    `json:"img"` // art path on zilkroad.com, e.g. /api/art/9697?ap=23
	Traits     [6]string `json:"traits"`
	Rank       int       `json:"rank,omitempty"` // 0 when unranked, as the Echoes are
	Score      float64   `json:"score,omitempty"`
	Purged     bool      `json:"purged,omitempty"`
	Apparition int       `json:"apparition,omitempty"` // slot of the apparition or Echo the token became, 0 if none
	Echo       int       `json:"echo,omitempty"`       // Echo number when that slot is an Echo
	Listed     bool      `json:"listed,omitempty"`
	Ask        string    `json:"ask,omitempty"`  // ZEC, as the API writes it
	Bid        string    `json:"bid,omitempty"`  // best open bid, ZEC
	Last       string    `json:"last,omitempty"` // last sale, ZEC
	ListedAt   string    `json:"listedAt,omitempty"`
	Auction    bool      `json:"auction,omitempty"`
	PurgedFor  int       `json:"purgedFor,omitempty"` // slot of the apparition or Echo this token was purged to unveil

	Art art.Art `json:"-"`
}

// Apparition is a work that purging tokens unveiled, in the slot the API numbers it by: the
// 26 apparitions, 26 tokens each, and after them the 26 Echoes by Fedor, 13 tokens each.
type Apparition struct {
	Slot       int    `json:"slot"`
	Echo       int    `json:"echo,omitempty"` // Echo number, 0 for an apparition
	Token      int    `json:"token"`
	Name       string `json:"name"` // Apparition 01, Echo #1
	UnlockedAt string `json:"unlockedAt"`
}

// Meta describes the snapshot the atlas was baked from.
type Meta struct {
	Format      int                       `json:"format"`
	Snapshot    string                    `json:"snapshot"`   // the API's collection version
	SnapshotAt  string                    `json:"snapshotAt"` // when the API took the snapshot
	Minted      int                       `json:"minted"`
	Supply      int                       `json:"supply"` // minted minus purged
	Purged      int                       `json:"purged"`
	Counts      map[string]map[string]int `json:"counts"` // live tokens per trait value
	Apparitions []Apparition              `json:"apparitions"`
}

// ApparitionBySlot returns the apparition or Echo in a slot.
func (m *Meta) ApparitionBySlot(slot int) (Apparition, bool) {
	for _, a := range m.Apparitions {
		if a.Slot == slot {
			return a, true
		}
	}
	return Apparition{}, false
}

// Atlas is the decoded collection, tokens in ID order.
type Atlas struct {
	Meta   Meta
	Tokens []Token
}

type file struct {
	Meta   Meta    `json:"meta"`
	Tokens []Token `json:"tokens"`
}

// Encode writes the atlas: a gzip stream of the header, the metadata as JSON and one record
// per token (palette size - 1 in two bytes, palette, then pixel, texture and dot planes of
// 676 bytes and, for a palette of more than 256 colours, the high bytes of the pixel and dot
// planes).
func Encode(w io.Writer, a *Atlas) error {
	meta, err := json.Marshal(file{a.Meta, a.Tokens})
	if err != nil {
		return err
	}
	zw, err := gzip.NewWriterLevel(w, gzip.BestCompression)
	if err != nil {
		return err
	}
	bw := bufio.NewWriter(zw)
	bw.Write(magic[:])
	bw.WriteByte(Format)
	binary.Write(bw, binary.LittleEndian, uint32(len(meta)))
	bw.Write(meta)
	for _, t := range a.Tokens {
		p := t.Art.Palette
		if len(p) == 0 || len(p) > 1<<16 {
			return fmt.Errorf("atlas: token %d has %d palette entries", t.ID, len(p))
		}
		wide := len(p) > 256
		if wide != (t.Art.PixHi != nil) || wide != (t.Art.DotHi != nil) {
			return fmt.Errorf("atlas: token %d has %d palette entries, its high planes say otherwise", t.ID, len(p))
		}
		binary.Write(bw, binary.LittleEndian, uint16(len(p)-1))
		for _, c := range p {
			bw.Write(c[:])
		}
		bw.Write(t.Art.Pix)
		bw.Write(t.Art.Tex)
		bw.Write(t.Art.Dot)
		if wide {
			bw.Write(t.Art.PixHi)
			bw.Write(t.Art.DotHi)
		}
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	return zw.Close()
}

// Decode reads an atlas written by Encode. Art planes alias one shared buffer.
func Decode(r io.Reader) (*Atlas, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	if len(raw) < 9 || !bytes.Equal(raw[:4], magic[:]) {
		return nil, errors.New("atlas: not an atlas file")
	}
	if raw[4] != Format {
		return nil, fmt.Errorf("atlas: format %d, want %d (re-run cmd/bake)", raw[4], Format)
	}
	n := int(binary.LittleEndian.Uint32(raw[5:9]))
	if 9+n > len(raw) {
		return nil, errors.New("atlas: truncated metadata")
	}
	var f file
	if err := json.Unmarshal(raw[9:9+n], &f); err != nil {
		return nil, fmt.Errorf("atlas: metadata: %w", err)
	}
	rest := raw[9+n:]
	for i := range f.Tokens {
		if len(rest) < 2 {
			return nil, errors.New("atlas: truncated art")
		}
		np := int(binary.LittleEndian.Uint16(rest)) + 1
		planes := 3
		if np > 256 {
			planes = 5
		}
		need := 2 + np*3 + planes*art.Cells
		if len(rest) < need {
			return nil, errors.New("atlas: truncated art")
		}
		pal := make([]art.RGB, np)
		for j := range pal {
			copy(pal[j][:], rest[2+j*3:])
		}
		plane := func(k int) []uint8 {
			from := 2 + np*3 + k*art.Cells
			return rest[from : from+art.Cells : from+art.Cells]
		}
		a := art.Art{Palette: pal, Pix: plane(0), Tex: plane(1), Dot: plane(2)}
		if planes == 5 {
			a.PixHi, a.DotHi = plane(3), plane(4)
		}
		f.Tokens[i].Art = a
		rest = rest[need:]
	}
	if len(rest) != 0 {
		return nil, errors.New("atlas: trailing data")
	}
	return &Atlas{Meta: f.Meta, Tokens: f.Tokens}, nil
}
