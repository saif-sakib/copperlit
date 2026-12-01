package tray

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"

	"github.com/Saif-Sakib/upsolve_tracker/desktop/internal/model"
)

const iconSize = 48

func platformAppIcon(pngData []byte) []byte {
	if runtime.GOOS != "windows" {
		return pngData
	}
	dimensions, err := png.DecodeConfig(bytes.NewReader(pngData))
	if err != nil || dimensions.Width > 256 || dimensions.Height > 256 {
		return nil
	}
	return wrapPNGAsICO(pngData, dimensions.Width, dimensions.Height)
}

// RenderIcon renders a Pomodorolm-style dynamic circular progress ring icon
// with smooth 4x4 supersampled anti-aliasing. Returns PNG on Linux/macOS and
// ICO-wrapped PNG on Windows.
func RenderIcon(snap model.TimerSnapshot, pulse bool) []byte {
	pngData := renderPNG(snap, pulse)
	if runtime.GOOS == "windows" {
		return wrapPNGAsICO(pngData, iconSize, iconSize)
	}
	return pngData
}

func renderPNG(snap model.TimerSnapshot, pulse bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))

	ringColor, sweepFrac, isPaused, isIdle := visualState(snap, pulse)
	cx, cy := float64(iconSize)/2.0, float64(iconSize)/2.0

	bgCol := color.NRGBA{17, 24, 39, 255}
	rimCol := color.NRGBA{51, 65, 85, 255}
	trackCol := color.NRGBA{30, 41, 59, 255}
	whiteCol := color.NRGBA{248, 250, 252, 255}

	const samples = 4
	const invSamples2 = 1.0 / float64(samples*samples)

	for py := 0; py < iconSize; py++ {
		for px := 0; px < iconSize; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < samples; sy++ {
				y := float64(py) + (float64(sy)+0.5)/float64(samples)
				for sx := 0; sx < samples; sx++ {
					x := float64(px) + (float64(sx)+0.5)/float64(samples)
					c := samplePixel(x, y, cx, cy, bgCol, rimCol, trackCol, ringColor, whiteCol, sweepFrac, isPaused, isIdle, snap.Overtime, snap.Running)
					af := float64(c.A) / 255.0
					rSum += float64(c.R) * af
					gSum += float64(c.G) * af
					bSum += float64(c.B) * af
					aSum += af
				}
			}
			avgA := aSum * invSamples2
			if avgA <= 0.001 {
				continue
			}
			invA := 1.0 / (avgA * float64(samples*samples))
			img.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(rSum * invA),
				G: clampByte(gSum * invA),
				B: clampByte(bSum * invA),
				A: clampByte(avgA * 255.0),
			})
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func samplePixel(
	x, y, cx, cy float64,
	bgCol, rimCol, trackCol, ringCol, whiteCol color.NRGBA,
	sweepFrac float64,
	isPaused, isIdle, overtime, running bool,
) color.NRGBA {
	dx, dy := x-cx, y-cy
	dist := math.Hypot(dx, dy)

	const outerR = 22.0
	if dist > outerR {
		return color.NRGBA{}
	}
	if dist > outerR-1.4 {
		return rimCol
	}

	// Progress ring annulus [12.5, 19.0]
	if dist >= 12.2 && dist <= 19.2 {
		// Clockwise angle from 12 o'clock in [0, 1)
		ang := math.Atan2(dx, -dy) / (2 * math.Pi)
		if ang < 0 {
			ang += 1.0
		}
		if isIdle {
			// Clean 3/4 brand arc when idle
			if ang <= 0.78 {
				return ringCol
			}
			return trackCol
		}
		if ang <= sweepFrac {
			return ringCol
		}
		return trackCol
	}

	// Center glyph
	if isPaused {
		// Two crisp vertical pause bars
		if math.Abs(dy) <= 5.5 && ((dx >= -5.2 && dx <= -1.8) || (dx >= 1.8 && dx <= 5.2)) {
			return whiteCol
		}
		return bgCol
	}
	if overtime {
		if dist <= 5.6 {
			return ringCol
		}
		return bgCol
	}
	if running {
		if dist <= 4.4 {
			return whiteCol
		}
		return bgCol
	}
	if isIdle && dist <= 3.8 {
		return color.NRGBA{251, 191, 36, 255}
	}
	return bgCol
}

func visualState(snap model.TimerSnapshot, pulse bool) (ring color.NRGBA, sweep float64, paused bool, idle bool) {
	if snap.Overtime {
		if pulse {
			return color.NRGBA{252, 165, 165, 255}, 1.0, false, false
		}
		return color.NRGBA{239, 68, 68, 255}, 1.0, false, false
	}
	if !snap.Running && snap.ElapsedMs > 0 {
		s := snap.Progress
		if snap.Mode == "up" {
			s = 1.0
		}
		return color.NRGBA{245, 158, 11, 255}, clamp01(s), true, false
	}
	if !snap.Running {
		return color.NRGBA{56, 189, 248, 255}, 0.78, false, true
	}
	if snap.Mode == "up" {
		return color.NRGBA{34, 197, 94, 255}, clamp01(math.Max(0.08, snap.Progress)), false, false
	}
	return gradientColor(snap.Progress), clamp01(snap.Progress), false, false
}

// Pomodorolm-inspired remaining-time gradient:
// 1.0 -> 0.5: Emerald (#22C55E) -> Cyan (#06B6D4)
// 0.5 -> 0.2: Cyan (#06B6D4) -> Amber (#F59E0B)
// 0.2 -> 0.0: Amber (#F59E0B) -> Crimson (#EF4444)
func gradientColor(rem float64) color.NRGBA {
	p := clamp01(rem)
	emerald := color.NRGBA{34, 197, 94, 255}
	cyan := color.NRGBA{6, 182, 212, 255}
	amber := color.NRGBA{245, 158, 11, 255}
	crimson := color.NRGBA{239, 68, 68, 255}

	if p >= 0.5 {
		t := (1.0 - p) / 0.5
		return lerpColor(emerald, cyan, t)
	}
	if p >= 0.2 {
		t := (0.5 - p) / 0.3
		return lerpColor(cyan, amber, t)
	}
	t := (0.2 - p) / 0.2
	return lerpColor(amber, crimson, t)
}

func lerpColor(a, b color.NRGBA, t float64) color.NRGBA {
	t = clamp01(t)
	return color.NRGBA{
		R: uint8(math.Round(float64(a.R) + (float64(b.R)-float64(a.R))*t)),
		G: uint8(math.Round(float64(a.G) + (float64(b.G)-float64(a.G))*t)),
		B: uint8(math.Round(float64(a.B) + (float64(b.B)-float64(a.B))*t)),
		A: 255,
	}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func clampByte(v float64) uint8 {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func wrapPNGAsICO(pngData []byte, w, h int) []byte {
	out := make([]byte, 22+len(pngData))
	// ICONDIR: reserved=0, type=1 (icon), count=1
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], 1)
	// ICONDIRENTRY
	wb := byte(w)
	if w >= 256 {
		wb = 0
	}
	hb := byte(h)
	if h >= 256 {
		hb = 0
	}
	out[6] = wb
	out[7] = hb
	out[8] = 0
	out[9] = 0
	binary.LittleEndian.PutUint16(out[10:12], 1)
	binary.LittleEndian.PutUint16(out[12:14], 32)
	binary.LittleEndian.PutUint32(out[14:18], uint32(len(pngData)))
	binary.LittleEndian.PutUint32(out[18:22], 22)
	copy(out[22:], pngData)
	return out
}
