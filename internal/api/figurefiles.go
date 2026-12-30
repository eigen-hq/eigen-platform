package api

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/draw"
	_ "image/gif" // what a person may bring
	"image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// What a person may bring as a figure (E-1720): any picture, a pet as Codex
// keeps it, or a model in glTF's one file, VRM included. All of it is somebody
// else's: it is measured, read and never run.
const (
	maxFigureFile = 20 << 20
	// A picture of more points than this takes too much memory once unpacked.
	maxPoints = 24_000_000
	// sentSide is the longer side of a picture as the picture model gets it.
	sentSide = 1536
	// The sheet of a pet: eight frames a row, nine rows, and more in what
	// newer ones add below.
	petWide, petHigh, petRow, petRowsMost = 1536, 1872, 208, 16
	maxModelJSON                          = 4 << 20
	maxCorners                            = 1_500_000
)

// brought is a file somebody brought, by what it is.
type brought struct {
	kind string // figurePet, figureModel or figureMade
	name string
	data []byte
	// mediaType of data.
	mediaType string
	// moves are the names of a model's animations.
	moves []string
	vrm   bool
}

// camera is a name a device or an app gave a file: nobody calls their cat that.
var camera = regexp.MustCompile(`(?i)^(img|image|dsc|pxl|photo|foto|bild|picture|screenshot|bildschirmfoto|whatsapp|unnamed|download|signal)\b|^(img|dsc|pxl)_|\d{4}|^[0-9a-f-]{16,}$`)

func notAFigure() *Error {
	return errorf(http.StatusUnsupportedMediaType, "I cannot make a figure from this file | A picture, a Codex pet (.zip or its picture) and a 3D model (.glb or .vrm) work. | Pick one of these.")
}

func readFigure(data []byte, name string) (brought, error) {
	b := brought{name: strings.TrimSuffix(name, path.Ext(name)), data: data}
	if camera.MatchString(b.name) {
		b.name = ""
	}
	switch {
	case len(data) == 0:
		return b, errorf(http.StatusBadRequest, "This file is empty | There is nothing in it. | Pick another one.")
	case bytes.HasPrefix(data, []byte("glTF")):
		b.kind, b.mediaType = figureModel, "model/gltf-binary"
		return b, b.readModel()
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		return b, b.readPet()
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return b, notAFigure()
	}
	if b.isSheet(c, format) {
		return b, nil
	}
	if c.Width*c.Height > maxPoints || min(c.Width, c.Height) < 64 {
		return b, errorf(http.StatusBadRequest, "This picture has the wrong size | It has %d by %d points. At least 64 each way work, and 24 million in all. | Pick another one.", c.Width, c.Height)
	}
	b.kind = figureMade
	return b, nil
}

// isSheet tells a pet's picture by its measures, which no photo has.
func (b *brought) isSheet(c image.Config, format string) bool {
	if c.Width != petWide || c.Height < petHigh || c.Height%petRow != 0 || c.Height/petRow > petRowsMost || format != "png" && format != "webp" {
		return false
	}
	b.kind, b.mediaType = figurePet, "image/"+format
	return true
}

func (b *brought) readPet() error {
	no := errorf(http.StatusBadRequest, "This is no Codex pet | In the .zip there has to be a pet.json and its picture, %d by %d points. | Download the pet again, or pick its picture alone.", petWide, petHigh)
	z, err := zip.NewReader(bytes.NewReader(b.data), int64(len(b.data)))
	if err != nil {
		return no
	}
	// It may lie in a folder. Only these two files are ever unpacked, in
	// memory and up to their limit.
	find := func(name string) *zip.File {
		for _, f := range z.File {
			if path.Clean("/"+f.Name) == path.Clean("/"+name) {
				return f
			}
		}
		return nil
	}
	i := slices.IndexFunc(z.File, func(f *zip.File) bool {
		return path.Base(f.Name) == "pet.json" && !strings.HasPrefix(f.Name, "__MACOSX/")
	})
	if i < 0 {
		return no
	}
	raw, err := unpack(z.File[i], 64<<10)
	if err != nil {
		return no
	}
	var pet struct {
		Name  string `json:"displayName"`
		Sheet string `json:"spritesheetPath"`
	}
	if json.Unmarshal(raw, &pet) != nil {
		return no
	}
	if pet.Sheet == "" {
		pet.Sheet = "spritesheet.webp"
	}
	f := find(path.Join(path.Dir(z.File[i].Name), pet.Sheet))
	if f == nil {
		return no
	}
	if b.data, err = unpack(f, maxFigureFile); err != nil {
		return no
	}
	c, format, err := image.DecodeConfig(bytes.NewReader(b.data))
	if err != nil || !b.isSheet(c, format) {
		return no
	}
	if pet.Name != "" {
		b.name = pet.Name
	}
	return nil
}

func unpack(f *zip.File, most int64) ([]byte, error) {
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := io.ReadAll(io.LimitReader(r, most+1))
	if err == nil && int64(len(data)) > most {
		err = zip.ErrFormat
	}
	return data, err
}

// readModel looks into a .glb: one file that names no other, and not more of
// it than a phone can draw.
func (b *brought) readModel() error {
	broken := errorf(http.StatusBadRequest, "This 3D model is damaged | I cannot read it to the end. | Export it again as .glb or .vrm.")
	d := b.data
	if len(d) < 20 || binary.LittleEndian.Uint32(d[4:]) != 2 || int64(binary.LittleEndian.Uint32(d[8:])) != int64(len(d)) || string(d[16:20]) != "JSON" {
		return broken
	}
	n := int64(binary.LittleEndian.Uint32(d[12:]))
	if n > maxModelJSON || 20+n > int64(len(d)) {
		return broken
	}
	type outside struct {
		URI string `json:"uri"`
	}
	var m struct {
		Buffers    []outside `json:"buffers"`
		Images     []outside `json:"images"`
		Animations []struct {
			Name string `json:"name"`
		} `json:"animations"`
		Accessors []struct {
			Count int64 `json:"count"`
		} `json:"accessors"`
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
			} `json:"primitives"`
		} `json:"meshes"`
		Used   []string `json:"extensionsUsed"`
		Needed []string `json:"extensionsRequired"`
	}
	if err := json.Unmarshal(d[20:20+n], &m); err != nil || len(m.Meshes) == 0 {
		return broken
	}
	for _, o := range append(m.Buffers, m.Images...) {
		if o.URI != "" && !strings.HasPrefix(o.URI, "data:") {
			return errorf(http.StatusBadRequest, "A part of this 3D model is missing | It lies in another file. | Export it as one file, with its pictures in it (.glb).")
		}
	}
	// Unpacking these takes a program the page does not run.
	for _, x := range []string{"KHR_draco_mesh_compression", "EXT_meshopt_compression", "KHR_meshopt_compression", "KHR_texture_basisu"} {
		if slices.Contains(m.Needed, x) {
			return errorf(http.StatusBadRequest, "This 3D model is packed too tightly | It was exported with compression. | Export it again without compression.")
		}
	}
	var corners int64
	for _, mesh := range m.Meshes {
		for _, p := range mesh.Primitives {
			if i, ok := p.Attributes["POSITION"]; ok && i >= 0 && i < len(m.Accessors) {
				corners += m.Accessors[i].Count
			}
		}
	}
	if corners > maxCorners {
		return errorf(http.StatusBadRequest, "This 3D model is too detailed | It would be slow on a phone. | Export it with fewer polygons.")
	}
	for _, a := range m.Animations {
		if a.Name != "" && len(b.moves) < 100 {
			b.moves = append(b.moves, cut(a.Name, 80))
		}
	}
	b.vrm = slices.Contains(m.Used, "VRM") || slices.Contains(m.Used, "VRMC_vrm")
	return nil
}

// Colours the figure stands before while it is made. The page takes the
// colour away again, so it is one the figure does not have.
const (
	backGreen   = "#00B140"
	backMagenta = "#E000C8"
)

// decodes is held by the one picture that is unpacked: a small file can take
// hundreds of megabytes then, and the API has 512.
var decodes = make(chan struct{}, 1)

// oneDecodes waits for the turn to unpack a picture; who got it reads decodes
// once it is done.
func oneDecodes(ctx context.Context) error {
	select {
	case decodes <- struct{}{}:
		return nil
	case <-ctx.Done():
	case <-time.After(20 * time.Second):
	}
	return errBusy()
}

// forModel is a picture as the picture model gets it: upright, not larger than
// it needs, and without what a phone writes into it, such as the place. back is
// the colour to stand before.
func forModel(data []byte) (out []byte, back string, err error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", notAFigure()
	}
	size := img.Bounds().Size()
	if long := max(size.X, size.Y); long > sentSide {
		size = image.Pt(max(1, size.X*sentSide/long), max(1, size.Y*sentSide/long))
	}
	// Halved first: the fine scaling holds 32 bytes for each point of a column of the result.
	for b := img.Bounds(); b.Dx() >= 2*size.X && b.Dy() >= 2*size.Y; b = img.Bounds() {
		half := image.NewRGBA(image.Rect(0, 0, b.Dx()/2, b.Dy()/2))
		xdraw.ApproxBiLinear.Scale(half, half.Rect, img, b, xdraw.Src, nil)
		img = half
	}
	small := image.NewRGBA(image.Rectangle{Max: size})
	draw.Draw(small, small.Rect, image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(small, small.Rect, img, img.Bounds(), xdraw.Over, nil)
	small = upright(small, turned(data))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, small, &jpeg.Options{Quality: 92}); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), backFor(small), nil
}

// backFor is green unless the middle of the picture has much of it.
func backFor(img *image.RGBA) string {
	b, green, all := img.Bounds(), 0, 0
	in := b.Inset(min(b.Dx(), b.Dy()) / 5)
	for y := in.Min.Y; y < in.Max.Y; y += 4 {
		for x := in.Min.X; x < in.Max.X; x += 4 {
			c := img.RGBAAt(x, y)
			all++
			if int(c.G) > int(c.R)+30 && int(c.G) > int(c.B)+30 {
				green++
			}
		}
	}
	if green*12 > all {
		return backMagenta
	}
	return backGreen
}

// turned is how a camera says that its picture lies (EXIF's orientation, 1 to
// 8), 1 for none.
func turned(d []byte) int {
	if !bytes.HasPrefix(d, []byte{0xff, 0xd8}) {
		return 1
	}
	for i := 2; i+4 <= len(d) && d[i] == 0xff && d[i+1] != 0xda; {
		n := int(binary.BigEndian.Uint16(d[i+2:]))
		if i+2+n > len(d) || n < 2 {
			return 1
		}
		part := d[i+4 : i+2+n]
		i += 2 + n
		if d[i-n-1] != 0xe1 || !bytes.HasPrefix(part, []byte("Exif\x00\x00")) {
			continue
		}
		t := part[6:]
		var o binary.ByteOrder = binary.BigEndian
		if bytes.HasPrefix(t, []byte("II")) {
			o = binary.LittleEndian
		}
		if len(t) < 8 {
			return 1
		}
		at := int64(o.Uint32(t[4:]))
		if at+2 > int64(len(t)) {
			return 1
		}
		for k := range int64(o.Uint16(t[at:])) {
			e := at + 2 + k*12
			if e+12 > int64(len(t)) {
				return 1
			}
			if o.Uint16(t[e:]) == 0x0112 {
				if v := int(o.Uint16(t[e+8:])); v >= 1 && v <= 8 {
					return v
				}
				return 1
			}
		}
		return 1
	}
	return 1
}

func upright(img *image.RGBA, how int) *image.RGBA {
	if how == 1 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	size := image.Pt(w, h)
	if how >= 5 {
		size = image.Pt(h, w)
	}
	out := image.NewRGBA(image.Rectangle{Max: size})
	for y := range h {
		for x := range w {
			to := [9]image.Point{2: {w - 1 - x, y}, 3: {w - 1 - x, h - 1 - y}, 4: {x, h - 1 - y}, 5: {y, x}, 6: {h - 1 - y, x}, 7: {h - 1 - y, w - 1 - x}, 8: {y, w - 1 - x}}[how]
			out.SetRGBA(to.X, to.Y, img.RGBAAt(x, y))
		}
	}
	return out
}
