package pill

import "math"

type rgbaColor struct {
	r, g, b, a float64
}

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func blendOver(dst, src rgbaColor) rgbaColor {
	sa := clamp01(src.a)
	da := clamp01(dst.a)
	outA := sa + da*(1-sa)
	if outA <= 1e-6 {
		return rgbaColor{}
	}
	return rgbaColor{
		r: (src.r*sa + dst.r*da*(1-sa)) / outA,
		g: (src.g*sa + dst.g*da*(1-sa)) / outA,
		b: (src.b*sa + dst.b*da*(1-sa)) / outA,
		a: outA,
	}
}

func sdSegment(px, py, x1, y1, x2, y2 float64) float64 {
	vx := x2 - x1
	vy := y2 - y1
	wx := px - x1
	wy := py - y1
	vv := vx*vx + vy*vy
	if vv <= 1e-9 {
		return math.Hypot(wx, wy)
	}
	t := (wx*vx + wy*vy) / vv
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	return math.Hypot(px-(x1+vx*t), py-(y1+vy*t))
}

func sdRoundedRect(px, py, cx, cy, hw, hh, r float64) float64 {
	bx := hw - r
	by := hh - r
	dx := math.Abs(px-cx) - bx
	dy := math.Abs(py-cy) - by
	ox := math.Max(dx, 0)
	oy := math.Max(dy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(dx, dy), 0) - r
}

func accentColorForState(state State) rgbaColor {
	switch {
	case state.Overtime:
		if state.Pulse {
			return rgbaColor{1.0, 0.42, 0.42, 0.88}
		}
		return rgbaColor{0.97, 0.31, 0.35, 0.88}
	case state.Running:
		return rgbaColor{0.13, 0.77, 0.37, 0.88}
	case state.Paused:
		return rgbaColor{0.96, 0.62, 0.04, 0.88}
	default:
		return rgbaColor{0.58, 0.64, 0.72, 0.75}
	}
}

// Segment primitives inside normalized [0..1] x [0..1] glyph box.
type seg [4]float64

var digitSegments = map[rune][]seg{
	'0': {
		{0.18, 0.06, 0.82, 0.06},
		{0.82, 0.06, 0.90, 0.16},
		{0.90, 0.16, 0.90, 0.84},
		{0.90, 0.84, 0.82, 0.94},
		{0.82, 0.94, 0.18, 0.94},
		{0.18, 0.94, 0.10, 0.84},
		{0.10, 0.84, 0.10, 0.16},
		{0.10, 0.16, 0.18, 0.06},
	},
	'1': {
		{0.26, 0.22, 0.56, 0.06},
		{0.56, 0.06, 0.56, 0.94},
		{0.22, 0.94, 0.84, 0.94},
	},
	'2': {
		{0.12, 0.18, 0.28, 0.06},
		{0.28, 0.06, 0.76, 0.06},
		{0.76, 0.06, 0.88, 0.20},
		{0.88, 0.20, 0.88, 0.36},
		{0.88, 0.36, 0.12, 0.94},
		{0.12, 0.94, 0.90, 0.94},
	},
	'3': {
		{0.14, 0.10, 0.78, 0.06},
		{0.78, 0.06, 0.88, 0.20},
		{0.88, 0.20, 0.88, 0.38},
		{0.88, 0.38, 0.74, 0.49},
		{0.34, 0.49, 0.74, 0.49},
		{0.74, 0.49, 0.90, 0.60},
		{0.90, 0.60, 0.90, 0.82},
		{0.90, 0.82, 0.76, 0.94},
		{0.76, 0.94, 0.14, 0.90},
	},
	'4': {
		{0.74, 0.94, 0.74, 0.06},
		{0.74, 0.06, 0.08, 0.66},
		{0.08, 0.66, 0.92, 0.66},
	},
	'5': {
		{0.86, 0.06, 0.14, 0.06},
		{0.14, 0.06, 0.12, 0.46},
		{0.12, 0.46, 0.74, 0.46},
		{0.74, 0.46, 0.88, 0.58},
		{0.88, 0.58, 0.88, 0.82},
		{0.88, 0.82, 0.74, 0.94},
		{0.74, 0.94, 0.14, 0.92},
	},
	'6': {
		{0.78, 0.06, 0.28, 0.06},
		{0.28, 0.06, 0.12, 0.22},
		{0.12, 0.22, 0.12, 0.82},
		{0.12, 0.82, 0.24, 0.94},
		{0.24, 0.94, 0.76, 0.94},
		{0.76, 0.94, 0.88, 0.82},
		{0.88, 0.82, 0.88, 0.58},
		{0.88, 0.58, 0.76, 0.47},
		{0.76, 0.47, 0.12, 0.47},
	},
	'7': {
		{0.10, 0.06, 0.90, 0.06},
		{0.90, 0.06, 0.34, 0.94},
	},
	'8': {
		{0.20, 0.06, 0.80, 0.06},
		{0.80, 0.06, 0.88, 0.18},
		{0.88, 0.18, 0.88, 0.38},
		{0.88, 0.38, 0.76, 0.48},
		{0.76, 0.48, 0.24, 0.48},
		{0.24, 0.48, 0.12, 0.38},
		{0.12, 0.38, 0.12, 0.18},
		{0.12, 0.18, 0.20, 0.06},
		{0.24, 0.48, 0.10, 0.60},
		{0.10, 0.60, 0.10, 0.82},
		{0.10, 0.82, 0.22, 0.94},
		{0.22, 0.94, 0.78, 0.94},
		{0.78, 0.94, 0.90, 0.82},
		{0.90, 0.82, 0.90, 0.60},
		{0.90, 0.60, 0.76, 0.48},
	},
	'9': {
		{0.22, 0.94, 0.72, 0.94},
		{0.72, 0.94, 0.88, 0.78},
		{0.88, 0.78, 0.88, 0.18},
		{0.88, 0.18, 0.76, 0.06},
		{0.76, 0.06, 0.24, 0.06},
		{0.24, 0.06, 0.12, 0.18},
		{0.12, 0.18, 0.12, 0.42},
		{0.12, 0.42, 0.24, 0.53},
		{0.24, 0.53, 0.88, 0.53},
	},
	'+': {
		{0.50, 0.22, 0.50, 0.78},
		{0.12, 0.50, 0.88, 0.50},
	},
}

func glyphDist(r rune, lx, ly, gw, gh, strokeR float64) float64 {
	if r == ':' {
		cx := gw * 0.50
		d1 := math.Hypot(lx-cx, ly-gh*0.30) - strokeR*1.12
		d2 := math.Hypot(lx-cx, ly-gh*0.72) - strokeR*1.12
		return math.Min(d1, d2)
	}
	segs, ok := digitSegments[r]
	if !ok {
		return 1e6
	}
	minD := 1e6
	for _, s := range segs {
		d := sdSegment(lx, ly, s[0]*gw, s[1]*gh, s[2]*gw, s[3]*gh) - strokeR
		if d < minD {
			minD = d
		}
	}
	return minD
}

type positionedGlyph struct {
	ch rune
	x  float64
	w  float64
}

func layoutClockGlyphs(clockText string) ([]positionedGlyph, float64) {
	runes := []rune(clockText)
	out := make([]positionedGlyph, 0, len(runes))
	x := 0.0
	for i, ch := range runes {
		var w, adv float64
		switch {
		case ch == ':':
			w = 3.2
			adv = 5.4
		case ch == ' ':
			w = 0
			adv = 4.5
		default:
			w = 6.2
			adv = 8.4
		}
		if w > 0 {
			out = append(out, positionedGlyph{ch: ch, x: x, w: w})
		}
		if i+1 < len(runes) {
			x += adv
		} else {
			x += w
		}
	}
	return out, x
}

// RenderBGRA renders the translucent glass pill into a premultiplied-alpha BGRA buffer.
func RenderBGRA(state State) ([]byte, int, int) {
	w, h := PillDimensions(state.ClockText)
	buf := make([]byte, w*h*4)

	isLight := normalizeTheme(state.Theme) == "light"
	accent := accentColorForState(state)

	glyphs, textW := layoutClockGlyphs(state.ClockText)
	const (
		dotRadius   = 3.4
		dotToText   = 7.0
		glyphHeight = 11.2
		strokeR     = 0.85
	)
	contentW := dotRadius*2 + dotToText + textW
	startX := (float64(w) - contentW) / 2.0
	if startX < 9 {
		startX = 9
	}
	dotCX := startX + dotRadius
	dotCY := float64(h) / 2.0
	textX := dotCX + dotRadius + dotToText
	textY := (float64(h) - glyphHeight) / 2.0

	for i := range glyphs {
		glyphs[i].x += textX
	}

	var baseTop, baseBot rgbaColor
	if isLight {
		switch {
		case state.Overtime:
			baseTop = rgbaColor{0.99, 0.90, 0.91, 0.56}
			baseBot = rgbaColor{0.96, 0.82, 0.84, 0.50}
		case state.Running || state.Paused:
			baseTop = rgbaColor{0.97, 0.98, 1.00, 0.48}
			baseBot = rgbaColor{0.90, 0.93, 0.97, 0.42}
		default:
			baseTop = rgbaColor{0.95, 0.96, 0.98, 0.36}
			baseBot = rgbaColor{0.89, 0.91, 0.95, 0.30}
		}
	} else {
		switch {
		case state.Overtime:
			baseTop = rgbaColor{0.24, 0.08, 0.11, 0.50}
			baseBot = rgbaColor{0.14, 0.05, 0.07, 0.44}
		case state.Running || state.Paused:
			baseTop = rgbaColor{0.09, 0.13, 0.21, 0.42}
			baseBot = rgbaColor{0.05, 0.07, 0.13, 0.36}
		default:
			baseTop = rgbaColor{0.09, 0.13, 0.20, 0.30}
			baseBot = rgbaColor{0.05, 0.07, 0.12, 0.24}
		}
	}

	var textColor, shadowColor rgbaColor
	if isLight {
		textColor = rgbaColor{0.06, 0.09, 0.16, 0.88}
		if state.Overtime {
			textColor = rgbaColor{0.62, 0.10, 0.15, 0.92}
		}
		shadowColor = rgbaColor{1.0, 1.0, 1.0, 0.38}
	} else {
		textColor = rgbaColor{0.97, 0.98, 0.99, 0.90}
		if state.Overtime {
			textColor = rgbaColor{1.0, 0.86, 0.86, 0.94}
		}
		shadowColor = rgbaColor{0.0, 0.0, 0.0, 0.48}
	}

	var rimNeutral rgbaColor
	if isLight {
		rimNeutral = rgbaColor{1.0, 1.0, 1.0, 0.48}
	} else {
		rimNeutral = rgbaColor{1.0, 1.0, 1.0, 0.20}
	}
	rimAlpha := 0.34
	if isLight {
		rimAlpha = 0.44
	}
	rimColor := rgbaColor{
		r: lerp(rimNeutral.r, accent.r, 0.42),
		g: lerp(rimNeutral.g, accent.g, 0.42),
		b: lerp(rimNeutral.b, accent.b, 0.42),
		a: rimAlpha,
	}
	if !state.Running && !state.Paused && !state.Overtime {
		rimColor = rimNeutral
	}

	hw := float64(w) / 2.0
	hh := float64(h) / 2.0
	hasBar := (normalizeMode(state.Mode) == "down" && clamp01(state.Progress) > 0) || state.Overtime
	barFrac := clamp01(state.Progress)
	if state.Overtime {
		barFrac = 1.0
	}

	subOffsets := [4][2]float64{
		{0.25, 0.25},
		{0.75, 0.25},
		{0.25, 0.75},
		{0.75, 0.75},
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			px := float64(x) + 0.5
			py := float64(y) + 0.5

			capsuleDist := sdRoundedRect(px, py, hw, hh, hw, hh, hh)
			capsuleCov := clamp01(0.5 - capsuleDist)
			if capsuleCov <= 0 {
				continue
			}

			vt := clamp01(py / float64(h))
			col := rgbaColor{
				r: lerp(baseTop.r, baseBot.r, vt),
				g: lerp(baseTop.g, baseBot.g, vt),
				b: lerp(baseTop.b, baseBot.b, vt),
				a: lerp(baseTop.a, baseBot.a, vt),
			}

			// Top frosted specular sheen inside the upper half of the glass.
			if vt < 0.52 {
				sheenPeak := 0.11
				if isLight {
					sheenPeak = 0.16
				}
				sheenA := (1.0 - vt/0.52) * sheenPeak
				col = blendOver(col, rgbaColor{1.0, 1.0, 1.0, sheenA})
			}

			// Bottom countdown / overtime progress bar clipped inside the capsule.
			if hasBar && py >= float64(h)-2.5 {
				trackA := clamp01(py - (float64(h) - 2.5))
				col = blendOver(col, rgbaColor{accent.r, accent.g, accent.b, trackA * 0.12})
				barEdge := barFrac * float64(w)
				if px <= barEdge+0.5 {
					xCov := clamp01(barEdge - px + 0.5)
					yCov := clamp01(py - (float64(h) - 2.3))
					col = blendOver(col, rgbaColor{accent.r, accent.g, accent.b, xCov * yCov * 0.78})
				}
			}

			// Glowing status dot + halo.
			dotDist := math.Hypot(px-dotCX, py-dotCY)
			if dotDist < 8.5 && (state.Running || state.Paused || state.Overtime) {
				haloT := clamp01(1.0 - dotDist/8.5)
				haloA := haloT * haloT * 0.30
				if state.Overtime && state.Pulse {
					haloA = haloT * haloT * 0.46
				}
				col = blendOver(col, rgbaColor{accent.r, accent.g, accent.b, haloA})
			}
			dotCov := clamp01(0.5 - (dotDist - dotRadius))
			if dotCov > 0 {
				dc := accent
				if math.Hypot(px-(dotCX-0.8), py-(dotCY-0.8)) < 1.5 {
					dc = rgbaColor{lerp(accent.r, 1, 0.30), lerp(accent.g, 1, 0.30), lerp(accent.b, 1, 0.30), accent.a}
				}
				dc.a *= dotCov
				col = blendOver(col, dc)
			}

			// 2x2 supersampled glyph shadow + foreground pass.
			var shadowCovSum, glyphCovSum float64
			for _, off := range subOffsets {
				sx := float64(x) + off[0]
				sy := float64(y) + off[1]

				minTextD := 1e6
				minShadowD := 1e6
				for _, g := range glyphs {
					if sx >= g.x-2.5 && sx <= g.x+g.w+2.5 {
						d := glyphDist(g.ch, sx-g.x, sy-textY, g.w, glyphHeight, strokeR)
						if d < minTextD {
							minTextD = d
						}
					}
					if sx >= g.x-2.5 && sx <= g.x+g.w+3.5 {
						sd := glyphDist(g.ch, sx-g.x, sy-0.8-textY, g.w, glyphHeight, strokeR)
						if sd < minShadowD {
							minShadowD = sd
						}
					}
				}
				glyphCovSum += clamp01(0.5 - minTextD)
				shadowCovSum += clamp01(0.5 - minShadowD)
			}
			shadowCov := shadowCovSum * 0.25
			glyphCov := glyphCovSum * 0.25
			if shadowCov > 0 {
				sc := shadowColor
				sc.a *= shadowCov
				col = blendOver(col, sc)
			}
			if glyphCov > 0 {
				tc := textColor
				tc.a *= glyphCov
				col = blendOver(col, tc)
			}

			// Crisp 1px frosted glass rim along the inside of the capsule boundary.
			if capsuleDist >= -1.45 && capsuleDist <= 0.35 {
				rimCov := clamp01(1.0 - math.Abs(capsuleDist+0.55)/0.85)
				rc := rimColor
				rc.a *= rimCov
				col = blendOver(col, rc)
			}

			finalA := clamp01(col.a * capsuleCov)
			aByte := uint8(math.Round(finalA * 255.0))
			if aByte == 0 {
				continue
			}
			idx := (y*w + x) * 4
			buf[idx+0] = uint8(math.Round(clamp01(col.b) * float64(aByte)))
			buf[idx+1] = uint8(math.Round(clamp01(col.g) * float64(aByte)))
			buf[idx+2] = uint8(math.Round(clamp01(col.r) * float64(aByte)))
			buf[idx+3] = aByte
		}
	}

	return buf, w, h
}
