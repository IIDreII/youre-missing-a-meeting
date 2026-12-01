// gen-icons generates the PNG icon assets for ymm.
// Run from the desktop/ directory: go run ./cmd/gen-icons/
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

var (
	col_indigo      = color.NRGBA{R: 79, G: 70, B: 229, A: 255}
	col_dark_indigo = color.NRGBA{R: 55, G: 48, B: 163, A: 255}
	col_white       = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	col_orange      = color.NRGBA{R: 249, G: 115, B: 22, A: 255}
)

func main() {
	if err := os.MkdirAll("internal/assets", 0o755); err != nil {
		panic(err)
	}
	save_png("internal/assets/icon_normal.png", calendar_icon(64, false))
	save_png("internal/assets/icon_alerted.png", calendar_icon(64, true))
	save_png("Icon.png", app_icon(1024))
}

func save_png(path string, img image.Image) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

// calendar_icon draws a flat calendar icon on a transparent background.
// Coordinates are defined in a 32-unit space and scaled by size/32.
// badge=true adds an orange alert dot in the top-right corner.
func calendar_icon(size int, badge bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	k := float64(size) / 32.0

	// Calendar body (rounded rect, indigo fill)
	fill_rrect(img, 3*k, 4.5*k, 29*k, 29.5*k, 2.5*k, col_indigo)

	// Header bar: top 25% of body, top corners rounded, darker shade
	fill_rrect_top(img, 3*k, 4.5*k, 29*k, 12*k, 2.5*k, col_dark_indigo)

	// Binding rings: white circles sitting on the top edge of the calendar
	fill_circle(img, 10*k, 4.5*k, 1.8*k, col_white)
	fill_circle(img, 22*k, 4.5*k, 1.8*k, col_white)

	// Calendar grid: 2 rows × 3 cols of white cells
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			cx := (4.5 + float64(col)*7.5) * k
			cy := (13.5 + float64(row)*7.0) * k
			fill_rect_f(img, cx, cy, cx+4.5*k, cy+4.5*k, col_white)
		}
	}

	// Orange badge dot (alert indicator)
	if badge {
		fill_circle(img, 27*k, 6*k, 4.5*k, col_orange)
	}

	return img
}

// app_icon draws a rounded-rect app icon (indigo background, white calendar inset).
func app_icon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	s := float64(size)

	// Indigo rounded-rect background (macOS-style corner radius)
	fill_rrect(img, 0, 0, s, s, s*0.18, col_indigo)

	// White calendar body, centered
	m := s * 0.14
	cx1 := m
	cy1 := s * 0.19
	cx2 := s - m
	cy2 := s * 0.84
	cr := s * 0.06

	fill_rrect(img, cx1, cy1, cx2, cy2, cr, col_white)

	// Header bar: dark indigo, top corners rounded
	ch := (cy2 - cy1) * 0.27
	fill_rrect_top(img, cx1, cy1, cx2, cy1+ch, cr, col_dark_indigo)

	// Binding rings (dark indigo circles on white)
	cal_w := cx2 - cx1
	fill_circle(img, cx1+cal_w*0.3, cy1, cal_w*0.055, col_dark_indigo)
	fill_circle(img, cx1+cal_w*0.7, cy1, cal_w*0.055, col_dark_indigo)

	// Calendar grid: 2 rows × 3 cols of dark indigo cells on white
	for row := 0; row < 2; row++ {
		for col := 0; col < 3; col++ {
			gx := cx1 + cal_w*(0.14+float64(col)*0.27)
			gy := cy1 + ch + (cy2-cy1-ch)*(0.12+float64(row)*0.44)
			gw := cal_w * 0.14
			gh := (cy2 - cy1 - ch) * 0.28
			fill_rect_f(img, gx, gy, gx+gw, gy+gh, col_dark_indigo)
		}
	}

	return img
}

// --- drawing primitives ---

func fill_rrect(img *image.NRGBA, x1, y1, x2, y2, r float64, c color.NRGBA) {
	for py := int(math.Floor(y1)); py < int(math.Ceil(y2)); py++ {
		for px := int(math.Floor(x1)); px < int(math.Ceil(x2)); px++ {
			if in_rrect(float64(px)+0.5, float64(py)+0.5, x1, y1, x2, y2, r) {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

// fill_rrect_top fills a rect with only the top two corners rounded.
func fill_rrect_top(img *image.NRGBA, x1, y1, x2, y2, r float64, c color.NRGBA) {
	for py := int(math.Floor(y1)); py < int(math.Ceil(y2)); py++ {
		for px := int(math.Floor(x1)); px < int(math.Ceil(x2)); px++ {
			if in_rrect_top(float64(px)+0.5, float64(py)+0.5, x1, y1, x2, y2, r) {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

func fill_circle(img *image.NRGBA, cx, cy, r float64, c color.NRGBA) {
	for py := int(math.Floor(cy - r)); py < int(math.Ceil(cy+r)); py++ {
		for px := int(math.Floor(cx - r)); px < int(math.Ceil(cx+r)); px++ {
			dx := float64(px) + 0.5 - cx
			dy := float64(py) + 0.5 - cy
			if dx*dx+dy*dy <= r*r {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

func fill_rect_f(img *image.NRGBA, x1, y1, x2, y2 float64, c color.NRGBA) {
	for py := int(math.Floor(y1)); py < int(math.Ceil(y2)); py++ {
		for px := int(math.Floor(x1)); px < int(math.Ceil(x2)); px++ {
			fpx := float64(px) + 0.5
			fpy := float64(py) + 0.5
			if fpx >= x1 && fpx < x2 && fpy >= y1 && fpy < y2 {
				img.SetNRGBA(px, py, c)
			}
		}
	}
}

func in_rrect(px, py, x1, y1, x2, y2, r float64) bool {
	if px < x1 || px >= x2 || py < y1 || py >= y2 {
		return false
	}
	var cx float64
	in_corner_x := false
	if px < x1+r {
		cx = x1 + r
		in_corner_x = true
	} else if px >= x2-r {
		cx = x2 - r
		in_corner_x = true
	}
	if !in_corner_x {
		return true
	}
	var cy float64
	if py < y1+r {
		cy = y1 + r
	} else if py >= y2-r {
		cy = y2 - r
	} else {
		return true
	}
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}

func in_rrect_top(px, py, x1, y1, x2, y2, r float64) bool {
	if px < x1 || px >= x2 || py < y1 || py >= y2 {
		return false
	}
	if py >= y1+r {
		return true
	}
	var cx float64
	if px < x1+r {
		cx = x1 + r
	} else if px >= x2-r {
		cx = x2 - r
	} else {
		return true
	}
	cy := y1 + r
	dx := px - cx
	dy := py - cy
	return dx*dx+dy*dy <= r*r
}
