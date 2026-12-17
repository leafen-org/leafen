// Package thumbs draws the small picture a drive shows of a picture file — on
// its tile and in the details pane — from the file's bytes: PNG, JPEG, GIF
// (its first frame), WebP, BMP and TIFF. Pictures come from whoever uploaded
// them, so drawing one is bounded: how many bytes and pixels a file may hold,
// and how much memory all the pictures being drawn may take at once.
package thumbs

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"runtime"
	"strings"

	_ "golang.org/x/image/bmp"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"
)

const (
	// MostBytes is the largest file a picture is drawn of: a larger one
	// shows its kind's icon.
	MostBytes = 64 << 20

	// CoverWidth is how wide a small picture is drawn to cover: it covers CoverWidth by coverHeight — the details pane's
	// and the tile's picture on a screen of two pixels to a point — and is
	// cut to keptSide where the file is much wider (from both sides) or
	// taller (from its foot), as both places show it.
	CoverWidth  = 560
	coverHeight = 424
	keptSide    = 1120

	// memory is what the pictures being drawn may hold at once; a picture
	// that would take more than all of it isn't drawn.
	memory = 192 << 20

	// headRead is how much of a file its size and turn are read from.
	headRead = 256 << 10

	quality = 82
)

var held = semaphore.NewWeighted(memory)

// share is the least of the memory each picture being drawn takes, so no
// more are drawn at once than half the processors, four at most: a folder of
// photos opened leaves the server its others.
var share = int64(memory / min(4, max(1, runtime.NumCPU()/2)))

// ErrNone is a file no small picture can be drawn of, now or later: not a
// picture after all, broken, or too large.
var ErrNone = errors.New("thumbs: no picture can be drawn of the file")

// Picture is a file's small picture, a JPEG, with the size of the picture it
// was drawn from as it stands (turned as its camera says).
type Picture struct {
	JPEG          []byte
	Width, Height int
}

// Draws says whether a kind of file has its small picture drawn here.
func Draws(mimeType string) bool {
	base, _, _ := strings.Cut(mimeType, ";")
	switch strings.ToLower(strings.TrimSpace(base)) {
	case "image/png", "image/apng", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp", "image/x-ms-bmp", "image/tiff":
		return true
	}
	return false
}

// Draw draws the small picture of a file of size bytes read from source. It
// waits for the memory it needs while others are drawn, until ctx ends.
// ErrNone says none can be drawn; any other error may pass.
func Draw(ctx context.Context, source io.ReadSeeker, size int64) (Picture, error) {
	return drawn(ctx, source, size, shrink)
}

// shownSide is the longest side, in pixels, of a picture drawn to be looked at.
const shownSide = 2560

// DrawWhole draws all of a picture, as large as a screen shows one, for
// someone who may see it and not take the file: what they get is drawn anew,
// with nothing of the file's own bytes.
func DrawWhole(ctx context.Context, source io.ReadSeeker, size int64) (Picture, error) {
	return drawn(ctx, source, size, func(whole image.Image, _ int) *image.RGBA {
		source := whole.Bounds()
		scale := min(1, shownSide/float64(max(source.Dx(), source.Dy())))
		reduced := average(whole, source, max(1, int(1/scale)/2))
		if scale == 1 {
			return reduced
		}
		shown := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(source.Dx())*scale+0.5)), max(1, int(float64(source.Dy())*scale+0.5))))
		draw.CatmullRom.Scale(shown, shown.Bounds(), reduced, reduced.Bounds(), draw.Src, nil)
		return shown
	})
}

func drawn(ctx context.Context, source io.ReadSeeker, size int64, shrink func(image.Image, int) *image.RGBA) (Picture, error) {
	if size <= 0 || size > MostBytes {
		return Picture{}, ErrNone
	}
	head := make([]byte, min(size, headRead))
	if _, err := io.ReadFull(source, head); err != nil {
		return Picture{}, err
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(head))
	if err != nil {
		// A picture whose size stands past the head, or not a picture.
		if _, err := source.Seek(0, io.SeekStart); err != nil {
			return Picture{}, err
		}
		if config, format, err = image.DecodeConfig(bufio.NewReader(source)); err != nil {
			return Picture{}, ErrNone
		}
	}
	if config.Width <= 0 || config.Height <= 0 {
		return Picture{}, ErrNone
	}
	turn := 1
	if format == "jpeg" {
		turn = orientation(head)
	}
	cost := costOf(config, format, head)
	if cost > memory {
		return Picture{}, ErrNone
	}
	cost = max(cost, share)
	if err := held.Acquire(ctx, cost); err != nil {
		return Picture{}, err
	}
	defer held.Release(cost)
	if _, err := source.Seek(0, io.SeekStart); err != nil {
		return Picture{}, err
	}
	whole, err := decode(source)
	if err != nil {
		return Picture{}, err
	}
	small := turned(shrink(whole, turn), turn)
	width, height := whole.Bounds().Dx(), whole.Bounds().Dy()
	if turn > 4 {
		width, height = height, width
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, small, &jpeg.Options{Quality: quality}); err != nil {
		return Picture{}, err
	}
	return Picture{JPEG: encoded.Bytes(), Width: width, Height: height}, nil
}

// decode reads the whole picture. A file that isn't what it says it is, or
// ends short, is ErrNone; the reader's own failure is its own error.
func decode(source io.Reader) (picture image.Image, err error) {
	defer func() {
		// A decoder that meets bytes it never expected is a broken file, not a
		// broken server.
		if met := recover(); met != nil {
			picture, err = nil, fmt.Errorf("%w: %v", ErrNone, met)
		}
	}()
	watched := &watching{from: source}
	picture, _, err = image.Decode(bufio.NewReaderSize(watched, 64<<10))
	if err != nil {
		if watched.failed != nil {
			return nil, watched.failed
		}
		return nil, ErrNone
	}
	return picture, nil
}

// watching remembers a reader's failure, which a decoder wraps as its own.
type watching struct {
	from   io.Reader
	failed error
}

func (reader *watching) Read(buffer []byte) (int, error) {
	n, err := reader.from.Read(buffer)
	if err != nil && err != io.EOF {
		reader.failed = err
	}
	return n, err
}

// costOf is the most memory drawing from a picture takes: its pixels
// decoded, and 8 MB for the bands and the small picture.
func costOf(config image.Config, format string, head []byte) int64 {
	perPixel := 4.0
	switch {
	case format == "jpeg":
		perPixel = samples(head)
	case config.ColorModel == color.RGBA64Model, config.ColorModel == color.NRGBA64Model:
		perPixel = 8
	case config.ColorModel == color.Gray16Model:
		perPixel = 2
	case config.ColorModel == color.GrayModel:
		perPixel = 1
	}
	return int64(float64(config.Width)*float64(config.Height)*perPixel) + 8<<20
}

// shrink draws the picture small enough to keep, on white, cutting what
// neither place it is shown in shows: both sides of a very wide one, the
// foot of a very tall one — as it is seen, turned by turn (orientation).
func shrink(whole image.Image, turn int) *image.RGBA {
	source := whole.Bounds()
	width, height := source.Dx(), source.Dy()
	toWidth, toHeight := CoverWidth, coverHeight
	if turn > 4 {
		toWidth, toHeight = toHeight, toWidth
	}
	// The scale at which the picture covers both places, never larger than it is.
	scale := min(1, max(float64(toWidth)/float64(width), float64(toHeight)/float64(height)))
	most := int(float64(keptSide) / scale)
	// A picture lying on its side is seen with its rows as columns; its foot is
	// where its turn puts it.
	sides := func(from, to int) (int, int) { return from + (to-from-most)/2, from + (to-from-most)/2 + most }
	foot := func(from, to int, first bool) (int, int) {
		if first {
			return to - most, to
		}
		return from, from + most
	}
	if width > most {
		if turn > 4 {
			source.Min.X, source.Max.X = foot(source.Min.X, source.Max.X, turn == 7 || turn == 8)
		} else {
			source.Min.X, source.Max.X = sides(source.Min.X, source.Max.X)
		}
	}
	if height > most {
		if turn > 4 {
			source.Min.Y, source.Max.Y = sides(source.Min.Y, source.Max.Y)
		} else {
			source.Min.Y, source.Max.Y = foot(source.Min.Y, source.Max.Y, turn == 3 || turn == 4)
		}
	}
	// By whole steps first, each a plain average, so the smooth step after
	// holds little more than the small picture however large the file is.
	step := max(1, int(1/scale)/2)
	reduced := average(whole, source, step)
	small := image.NewRGBA(image.Rect(0, 0, max(1, int(float64(source.Dx())*scale+0.5)), max(1, int(float64(source.Dy())*scale+0.5))))
	draw.CatmullRom.Scale(small, small.Bounds(), reduced, reduced.Bounds(), draw.Src, nil)
	return small
}

// average is the part of a picture in source on white, each step by step
// square of it one pixel, read a band of rows at a time.
func average(whole image.Image, source image.Rectangle, step int) *image.RGBA {
	across, down := (source.Dx()+step-1)/step, (source.Dy()+step-1)/step
	out := image.NewRGBA(image.Rect(0, 0, across, down))
	band := image.NewRGBA(image.Rect(0, 0, source.Dx(), step))
	sums := make([]uint32, across*3)
	counts := make([]uint32, across)
	for row := range down {
		clear(sums)
		clear(counts)
		rows := min(step, source.Dy()-row*step)
		draw.Draw(band, band.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(band, image.Rect(0, 0, source.Dx(), rows), whole, image.Pt(source.Min.X, source.Min.Y+row*step), draw.Over)
		for y := range rows {
			line := band.Pix[y*band.Stride : y*band.Stride+source.Dx()*4]
			for x := range source.Dx() {
				cell := x / step
				sums[cell*3] += uint32(line[x*4])
				sums[cell*3+1] += uint32(line[x*4+1])
				sums[cell*3+2] += uint32(line[x*4+2])
				counts[cell]++
			}
		}
		to := out.Pix[row*out.Stride:]
		for cell := range across {
			to[cell*4], to[cell*4+1], to[cell*4+2], to[cell*4+3] =
				uint8(sums[cell*3]/counts[cell]), uint8(sums[cell*3+1]/counts[cell]), uint8(sums[cell*3+2]/counts[cell]), 255
		}
	}
	return out
}
