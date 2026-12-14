package main

import (
	"flag"
	"fmt"
	"image"
	_ "image/png" // decoders
	"io"
	"math"
	"os"
	"strconv"
	"strings"

	_ "golang.org/x/image/bmp"
)

// runImgDiff is `joa-tools imgdiff [-region name=x,y,w,h]... [-ssim T]
// [-de T] A B` (docs/09 §3.4, §6): per region (default the whole image) the
// SSIM of the luminance and the mean CIE76 colour difference ΔE in Lab
// (sRGB, D65). It fails when a region's SSIM is below -ssim or its mean
// ΔE above -de. PNG and BMP are read.
func runImgDiff(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("imgdiff", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var regions regionList
	fs.Var(&regions, "region", "named region name=x,y,w,h (repeatable; default the whole image)")
	minSSIM := fs.Float64("ssim", 0.97, "minimum SSIM per region")
	maxDE := fs.Float64("de", 3, "maximum mean ΔE per region")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 2 {
		return fmt.Errorf("usage: joa-tools imgdiff [-region name=x,y,w,h]... [-ssim T] [-de T] A B")
	}
	var img [2]image.Image
	for i := range img {
		f, err := os.Open(fs.Arg(i))
		if err != nil {
			return err
		}
		img[i], _, err = image.Decode(f)
		f.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", fs.Arg(i), err)
		}
	}
	ba, bb := img[0].Bounds(), img[1].Bounds()
	if ba.Dx() != bb.Dx() || ba.Dy() != bb.Dy() {
		return fmt.Errorf("image sizes differ: %dx%d vs %dx%d", ba.Dx(), ba.Dy(), bb.Dx(), bb.Dy())
	}
	if len(regions) == 0 {
		regions = regionList{{name: "image", r: image.Rect(0, 0, ba.Dx(), ba.Dy())}}
	}
	fail := 0
	for _, rg := range regions {
		r := rg.r.Intersect(image.Rect(0, 0, ba.Dx(), ba.Dy()))
		if r.Empty() {
			return fmt.Errorf("region %s lies outside the image", rg.name)
		}
		s := ssim(img[0], img[1], r)
		de := meanDeltaE(img[0], img[1], r)
		ok := s >= *minSSIM && de <= *maxDE
		if !ok {
			fail++
		}
		fmt.Fprintf(stdout, "%-12s SSIM %.4f  ΔE %.3f  %s\n", rg.name, s, de, map[bool]string{true: "ok", false: "FAIL"}[ok])
	}
	if fail > 0 {
		return fmt.Errorf("%d region(s) out of tolerance", fail)
	}
	return nil
}

type namedRegion struct {
	name string
	r    image.Rectangle
}

type regionList []namedRegion

func (l *regionList) String() string { return fmt.Sprint(len(*l)) }

func (l *regionList) Set(v string) error {
	name, spec, ok := strings.Cut(v, "=")
	if !ok {
		return fmt.Errorf("region %q: want name=x,y,w,h", v)
	}
	p := strings.Split(spec, ",")
	if len(p) != 4 {
		return fmt.Errorf("region %q: want name=x,y,w,h", v)
	}
	var n [4]int
	for i, s := range p {
		x, err := strconv.Atoi(strings.TrimSpace(s))
		if err != nil {
			return fmt.Errorf("region %q: %w", v, err)
		}
		n[i] = x
	}
	if n[2] <= 0 || n[3] <= 0 {
		return fmt.Errorf("region %q: empty", v)
	}
	*l = append(*l, namedRegion{name: name, r: image.Rect(n[0], n[1], n[0]+n[2], n[1]+n[3])})
	return nil
}

// rgbAt returns 8-bit sRGB of image pixel (x, y) relative to its bounds.
func rgbAt(m image.Image, x, y int) (float64, float64, float64) {
	b := m.Bounds()
	r, g, bl, _ := m.At(b.Min.X+x, b.Min.Y+y).RGBA()
	return float64(r >> 8), float64(g >> 8), float64(bl >> 8)
}

func luma(m image.Image, x, y int) float64 {
	r, g, b := rgbAt(m, x, y)
	return 0.299*r + 0.587*g + 0.114*b
}

// ssimWindow and ssimStep: 8x8 windows every 4 pixels (a window that does
// not fit is clipped to the region); C1 = (0.01*255)^2, C2 = (0.03*255)^2.
const (
	ssimWindow = 8
	ssimStep   = 4
	ssimC1     = (0.01 * 255) * (0.01 * 255)
	ssimC2     = (0.03 * 255) * (0.03 * 255)
)

// ssim is the mean structural similarity of the luminance over r.
func ssim(a, b image.Image, r image.Rectangle) float64 {
	var sum float64
	var n int
	for y := r.Min.Y; y < r.Max.Y; y += ssimStep {
		for x := r.Min.X; x < r.Max.X; x += ssimStep {
			w := image.Rect(x, y, x+ssimWindow, y+ssimWindow).Intersect(r)
			var ma, mb, va, vb, cov float64
			cnt := float64(w.Dx() * w.Dy())
			for yy := w.Min.Y; yy < w.Max.Y; yy++ {
				for xx := w.Min.X; xx < w.Max.X; xx++ {
					ma += luma(a, xx, yy)
					mb += luma(b, xx, yy)
				}
			}
			ma, mb = ma/cnt, mb/cnt
			for yy := w.Min.Y; yy < w.Max.Y; yy++ {
				for xx := w.Min.X; xx < w.Max.X; xx++ {
					da, db := luma(a, xx, yy)-ma, luma(b, xx, yy)-mb
					va += da * da
					vb += db * db
					cov += da * db
				}
			}
			va, vb, cov = va/cnt, vb/cnt, cov/cnt
			sum += ((2*ma*mb + ssimC1) * (2*cov + ssimC2)) / ((ma*ma + mb*mb + ssimC1) * (va + vb + ssimC2))
			n++
		}
	}
	return sum / float64(n)
}

// meanDeltaE is the mean CIE76 ΔE over r.
func meanDeltaE(a, b image.Image, r image.Rectangle) float64 {
	var sum float64
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			l1, a1, b1 := lab(rgbAt(a, x, y))
			l2, a2, b2 := lab(rgbAt(b, x, y))
			sum += math.Sqrt((l1-l2)*(l1-l2) + (a1-a2)*(a1-a2) + (b1-b2)*(b1-b2))
		}
	}
	return sum / float64(r.Dx()*r.Dy())
}

// lab converts 8-bit sRGB to CIE L*a*b* (D65 white).
func lab(r, g, b float64) (float64, float64, float64) {
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	rl, gl, bl := lin(r), lin(g), lin(b)
	x := (0.4124*rl + 0.3576*gl + 0.1805*bl) / 0.95047
	y := 0.2126*rl + 0.7152*gl + 0.0722*bl
	z := (0.0193*rl + 0.1192*gl + 0.9505*bl) / 1.08883
	f := func(t float64) float64 {
		if t > 216.0/24389 {
			return math.Cbrt(t)
		}
		return (24389.0/27*t + 16) / 116
	}
	fx, fy, fz := f(x), f(y), f(z)
	return 116*fy - 16, 500 * (fx - fy), 200 * (fy - fz)
}
