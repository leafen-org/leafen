package pdfpages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"math"
	"runtime"
	"slices"
	"time"

	pdfium "github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/enums"
	pdfiumerrors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/responses"
	"github.com/klippa-app/go-pdfium/structs"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"

	"leafen.org/leafen/internal/hangulfont"
)

const (
	// sandboxPages is the sandbox's memory at most, in pages of 64 KB: 512 MB.
	sandboxPages = 8192
	// filesHeld and bytesHeld are the files kept open for their next page.
	filesHeld = 3
	bytesHeld = 96 << 20
	// writtenMost is the largest file written.
	writtenMost = 2*BytesMost + 32<<20
	quality     = 85
)

// engine is PDFium in its sandbox, with the files open in it.
type engine struct {
	runtime pdfium.Pool
	pdfium  pdfium.Pdfium
	files   []*file
	// broken is set where a call ended in a way that leaves the engine's
	// state unknown.
	broken bool
}

// file is a PDF open in the engine.
type file struct {
	key      string
	bytes    int
	document references.FPDF_DOCUMENT
	pages    int
	form     *references.FPDF_FORMHANDLE
}

func newEngine(ctx context.Context, cache string) (*engine, error) {
	config := wazero.NewRuntimeConfig()
	if runtime.GOOS == "ios" {
		// iOS lets no program make code as it runs.
		config = wazero.NewRuntimeConfigInterpreter()
	}
	config = config.WithMemoryLimitPages(sandboxPages).WithCloseOnContextDone(!runsApart()).
		WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling)
	if cache != "" {
		if kept, err := wazero.NewCompilationCacheWithDir(cache); err == nil {
			config = config.WithCompilationCache(kept)
		}
	}
	font, err := hangulfont.Regular()
	if err != nil {
		return nil, err
	}
	// Compiled on every core this process may use, where the cache hasn't it.
	pool, err := webassembly.Init(webassembly.Config{
		Context: experimental.WithCompilationWorkers(ctx, runtime.GOMAXPROCS(0)), MaxIdle: 1, MaxTotal: 1, RuntimeConfig: config, Stdout: io.Discard, Stderr: io.Discard,
		// The sandbox sees no file but the font, for what a PDF doesn't
		// carry: without a folder given, it would see the whole disk. The
		// font is under the root, not the root itself: PDFium stops looking
		// where it can't look at a folder's parent.
		FSConfig: wazero.NewFSConfig().WithFSMount(fontFolder{"usr/share/fonts/NotoSansKR-Regular.otf", font}, "/"),
	})
	if err != nil {
		return nil, err
	}
	made := &engine{runtime: pool}
	if err := made.renew(); err != nil {
		_ = pool.Close()
		return nil, err
	}
	return made, nil
}

// renew makes the sandbox anew, with no file open in it.
func (made *engine) renew() error {
	if made.pdfium != nil {
		_ = made.pdfium.Kill()
	}
	instance, err := made.runtime.GetInstance(time.Minute)
	made.pdfium, made.files, made.broken = instance, nil, false
	return err
}

func (made *engine) close() { _ = made.runtime.Close() }

// file is the PDF a request is about: held, or opened from its bytes; need
// says the bytes are needed.
func (made *engine) file(wanted request) (found *file, need bool, err error) {
	if wanted.Key != "" {
		if at := slices.IndexFunc(made.files, func(one *file) bool { return one.key == wanted.Key }); at >= 0 {
			found = made.files[at]
			made.files = append(slices.Delete(made.files, at, at+1), found)
			return found, false, nil
		}
	}
	if wanted.PDF == nil {
		return nil, true, nil
	}
	opened, err := made.pdfium.OpenDocument(&requests.OpenDocument{File: &wanted.PDF})
	if err != nil {
		if errors.Is(err, pdfiumerrors.ErrPassword) || errors.Is(err, pdfiumerrors.ErrSecurity) {
			return nil, false, fmt.Errorf("%w: %v", ErrProtected, err)
		}
		return nil, false, fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	one := &file{key: wanted.Key, bytes: len(wanted.PDF), document: opened.Document}
	count, err := made.pdfium.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: one.document})
	if err != nil || count.PageCount < 1 || count.PageCount > PagesMost {
		made.shut(one)
		return nil, false, fmt.Errorf("%w: it says it has no pages, or too many", ErrUnreadable)
	}
	one.pages = count.PageCount
	if one.key != "" {
		made.files = append(made.files, one)
		held := 0
		for at := len(made.files) - 1; at >= 0; at-- {
			held += made.files[at].bytes
			if len(made.files)-at > filesHeld || (held > bytesHeld && at < len(made.files)-1) {
				for _, old := range made.files[:at+1] {
					made.shut(old)
				}
				made.files = made.files[at+1:]
				break
			}
		}
	}
	return one, false, nil
}

func (made *engine) shut(one *file) {
	if one.form != nil {
		_, _ = made.pdfium.FPDFDOC_ExitFormFillEnvironment(&requests.FPDFDOC_ExitFormFillEnvironment{FormHandle: *one.form})
		one.form = nil
	}
	_, _ = made.pdfium.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: one.document})
}

func (one *file) page(index int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: one.document, Index: index}}
}

// size is how large a page is seen: what the file says, as far as a page can
// be. A page that gives none is a letter's, as PDFium and other readers take it.
func (made *engine) size(one *file, index int) (Size, error) {
	got, err := made.pdfium.FPDF_GetPageSizeByIndexF(&requests.FPDF_GetPageSizeByIndexF{Document: one.document, Index: index})
	if err != nil {
		return Size{}, fmt.Errorf("%w: page %d: %v", ErrUnreadable, index+1, err)
	}
	side := func(length float32, plain float64) float64 {
		if length := float64(length); !math.IsNaN(length) && length > 0 {
			return min(max(length, 1), sideMost)
		}
		return plain
	}
	return Size{side(got.Size.Width, 612), side(got.Size.Height, 792)}, nil
}

func (made *engine) sizes(one *file) ([]Size, error) {
	sizes := make([]Size, 0, one.pages)
	for index := range one.pages {
		// A page that can't be read is a blank one, as it is drawn.
		size, err := made.size(one, index)
		if err != nil {
			size = Size{612, 792}
		}
		sizes = append(sizes, size)
	}
	return sizes, nil
}

// pixels is a page's picture width pixels wide, or smaller.
func pixels(size Size, width int) (int, int) {
	wide, high := float64(width), float64(width)*size.Height/size.Width
	if over := wide * high / pixelsMost; over > 1 {
		wide, high = wide/math.Sqrt(over), high/math.Sqrt(over)
	}
	if long := max(wide, high) / 16_000; long > 1 {
		wide, high = wide/long, high/long
	}
	return max(1, int(math.Round(wide))), max(1, int(math.Round(high)))
}

const renderFlags = enums.FPDF_RENDER_FLAG_ANNOT | enums.FPDF_RENDER_FLAG_REVERSE_BYTE_ORDER

func (made *engine) draw(one *file, index, width int) ([]byte, error) {
	if index >= one.pages {
		return nil, fmt.Errorf("%w: it has %d pages", ErrUnreadable, one.pages)
	}
	size, err := made.size(one, index)
	if err != nil {
		return nil, err
	}
	wide, high := pixels(size, width)
	bitmap, err := made.pdfium.FPDFBitmap_Create(&requests.FPDFBitmap_Create{Width: wide, Height: high})
	if err != nil {
		return nil, err
	}
	defer func() {
		_, _ = made.pdfium.FPDFBitmap_Destroy(&requests.FPDFBitmap_Destroy{Bitmap: bitmap.Bitmap})
	}()
	if _, err := made.pdfium.FPDFBitmap_FillRect(&requests.FPDFBitmap_FillRect{Bitmap: bitmap.Bitmap, Width: wide, Height: high, Color: 0xFFFFFFFF}); err != nil {
		return nil, err
	}
	if _, err := made.pdfium.FPDF_RenderPageBitmap(&requests.FPDF_RenderPageBitmap{
		Bitmap: bitmap.Bitmap, Page: one.page(index), SizeX: wide, SizeY: high, Flags: renderFlags,
	}); err != nil {
		return nil, fmt.Errorf("%w: page %d: %v", ErrUnreadable, index+1, err)
	}
	// A form's fields are drawn apart from the page; one that can't be leaves the page as it is.
	if form := made.form(one); form != nil {
		_, _ = made.pdfium.FPDF_FFLDraw(&requests.FPDF_FFLDraw{
			FormHandle: *form, Bitmap: bitmap.Bitmap, Page: one.page(index), SizeX: wide, SizeY: high, Flags: renderFlags,
		})
	}
	drawn, err := made.pdfium.FPDFBitmap_GetBuffer(&requests.FPDFBitmap_GetBuffer{Bitmap: bitmap.Bitmap})
	if err != nil {
		return nil, err
	}
	if len(drawn.Buffer) < 4*wide*high {
		return nil, errors.New("the page's picture is short")
	}
	var packed bytes.Buffer
	picture := &image.RGBA{Pix: drawn.Buffer, Stride: len(drawn.Buffer) / high, Rect: image.Rect(0, 0, wide, high)}
	if err := jpeg.Encode(&packed, picture, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return packed.Bytes(), nil
}

// form is the file's form as the engine draws it, nil where it has none.
// Nothing in it acts: what its fields would do is left undone.
func (made *engine) form(one *file) *references.FPDF_FORMHANDLE {
	if one.form != nil {
		return one.form
	}
	kind, err := made.pdfium.FPDF_GetFormType(&requests.FPDF_GetFormType{Document: one.document})
	if err != nil || kind.FormType != enums.FPDF_FORMTYPE_ACRO_FORM {
		return nil
	}
	var opened *responses.FPDFDOC_InitFormFillEnvironment
	opened, err = made.pdfium.FPDFDOC_InitFormFillEnvironment(&requests.FPDFDOC_InitFormFillEnvironment{Document: one.document, FormFillInfo: structs.FPDF_FORMFILLINFO{
		Release:                func() {},
		FFI_Invalidate:         func(references.FPDF_PAGE, float64, float64, float64, float64) {},
		FFI_OutputSelectedRect: func(references.FPDF_PAGE, float64, float64, float64, float64) {},
		FFI_SetCursor:          func(enums.FXCT) {},
		FFI_SetTimer:           func(int, func(int)) int { return 0 },
		FFI_KillTimer:          func(int) {},
		FFI_GetLocalTime:       func() structs.FPDF_SYSTEMTIME { return structs.FPDF_SYSTEMTIME{} },
		FFI_OnChange:           func() {},
		FFI_GetPage:            func(references.FPDF_DOCUMENT, int) *references.FPDF_PAGE { return nil },
		FFI_GetCurrentPage:     func(references.FPDF_DOCUMENT) *references.FPDF_PAGE { return nil },
		FFI_GetRotation:        func(references.FPDF_PAGE) enums.FPDF_PAGE_ROTATION { return enums.FPDF_PAGE_ROTATION_NONE },
		FFI_ExecuteNamedAction: func(string) {},
		FFI_SetTextFieldFocus:  func(string, bool) {},
		FFI_DoURIAction:        func(string) {},
		FFI_DoGoToAction:       func(int, enums.FPDF_ZOOM_MODE, []float32) {},
	}})
	if err != nil {
		return nil
	}
	one.form = &opened.FormHandle
	return one.form
}
