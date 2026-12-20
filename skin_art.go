package main

// Procedural atmospheres for the skin gallery and the workspace backdrop.
//
// Bowel's packs describe their backgrounds as painted layers, texture
// images and scattered symbols. Vessel does not carry Bowel's layer renderer;
// instead each pack's mood is drawn here with the same primitives MyGo uses
// for the rest of the interface: paper, a few translucent washes, and the
// motif that names the skin (newsprint rules, phosphor scanlines, blueprint
// grid, sakura petals, ink mountains, crackle, halftone dots, aurora, embers,
// garland lights). Everything is behind the interface and takes no input.

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// skinNoise is a cheap deterministic scatter in [0, 1).
func skinNoise(i int) float32 {
	x := uint32(i+1)*2654435761 ^ 0x9e3779b9
	x ^= x >> 16
	x *= 0x7feb352d
	x ^= x >> 15
	return float32(x>>8) / float32(1<<24)
}

// skinAtmospheric reports whether a pack has a painted ground beyond its
// flat paper colour.
func skinAtmospheric(id string) bool {
	switch id {
	case "paper":
		return false
	}
	return true
}

// skinAccentOf resolves a pack's raw accent colour for the palette.
func skinAccentOf(def *skinDef, p *skinPalette) ui.Color {
	if c, err := parseSkinColor(skinAccentHex(def.Accent, p.dark)); err == nil {
		return c
	}
	return p.ink
}

func paintSkinAtmosphere(pt *ui.Painter, r ui.Rect, def *skinDef, p *skinPalette, preview bool) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	accent := skinAccentOf(def, p)
	radial := func(center ui.Point, radius float32, inner ui.Color) {
		skinWash(pt, r, center, radius, inner)
	}
	scanlines := func(gap float32, c ui.Color, from, to float32) {
		for y := from; y < to; y += gap {
			pt.Line(r.X, r.Y+y, r.X+r.W, r.Y+y, 1, c)
		}
	}
	switch def.ID {
	case "broadsheet":
		// Newsprint: warm stock with the faintest laid-paper ruling.
		pt.Fill(r, p.paper, 0)
		line := p.ink.Alpha(.022)
		for y := previewOffset(r, 9); y < r.H; y += 9 {
			pt.Line(r.X, r.Y+y, r.X+r.W, r.Y+y, 1, line)
		}

	case "phosphor":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .5, Y: .42}, r.W*.85, p.glow.Alpha(.10))
		scanlines(3, p.good.Alpha(.045), 0, r.H)
		// A slow phosphor flicker band near the top of the tube.
		pt.FillRadialGradient(r, ui.RadialGradient{
			Stops:  []ui.GradientStop{{Color: p.good.Alpha(.05), At: 0}, {Color: ui.Transparent, At: 1}},
			Center: ui.Point{X: .5, Y: .12}, Radius: r.H * .32,
		}, 0)

	case "neon":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .12, Y: .92}, r.W*.85, accent.Alpha(.22))
		radial(ui.Point{X: .92, Y: .12}, r.W*.78, p.route[0].Alpha(.18))
		radial(ui.Point{X: .62, Y: .9}, r.W*.45, p.route[1].Alpha(.10))

	case "blueprint":
		pt.Fill(r, p.paper, 0)
		step := float32(26)
		if preview {
			step = 13
		}
		minor := p.ink.Alpha(.055)
		major := p.ink.Alpha(.115)
		// Fine rules everywhere, a stronger one every fourth line.
		for i, x := 0, r.X+step/2; x < r.X+r.W; i, x = i+1, x+step {
			c := minor
			if i%4 == 2 {
				c = major
			}
			pt.Line(x, r.Y, x, r.Y+r.H, 1, c)
		}
		for i, y := 0, r.Y+step/2; y < r.Y+r.H; i, y = i+1, y+step {
			c := minor
			if i%4 == 2 {
				c = major
			}
			pt.Line(r.X, y, r.X+r.W, y, 1, c)
		}
		bracketColor := accent.Alpha(.75)
		arm := float32(12)
		if preview {
			arm = 8
		}
		drawSkinBrackets(pt, insetRect(r, 8, 8), arm, 1.6, bracketColor)

	case "sakura":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .8, Y: .12}, r.W*.75, p.route[3].Alpha(.08))
		radial(ui.Point{X: .12, Y: .85}, r.W*.65, accent.Alpha(.10))
		petals := 8
		if preview {
			petals = 9
		}
		for i := 0; i < petals; i++ {
			px := r.X + (0.04+0.92*skinNoise(i*7+1))*r.W
			py := r.Y + (0.06+0.86*skinNoise(i*7+2))*r.H
			size := (0.035 + 0.045*skinNoise(i*7+3)) * r.W
			if size > 11 {
				size = 11
			}
			if size < 4 {
				size = 4
			}
			angle := skinNoise(i*7+4) * 360
			alpha := float32(.20 + .22*skinNoise(i*7+5))
			c := accent
			if i%3 == 1 {
				c = p.route[2]
			}
			drawSkinPetal(pt, px, py, size, angle, c.Alpha(alpha))
		}
		// A few small drifting dots of light between the petals.
		for i := 0; i < 10; i++ {
			px := r.X + skinNoise(i*5+91)*r.W
			py := r.Y + skinNoise(i*5+92)*r.H
			rr := float32(1 + 1.4*skinNoise(i*5+93))
			pt.Fill(ui.Rect{X: px - rr, Y: py - rr, W: rr * 2, H: rr * 2}, p.ink.Alpha(.12), rr)
		}

	case "shanshui":
		pt.Fill(r, p.paper, 0)
		// Rice paper holds a wash of distant ridges fading into mist.
		radial(ui.Point{X: .22, Y: .18}, r.W*.8, p.ink.Alpha(.035))
		paintShanshuiRidges(pt, r, p, preview)

	case "celadon":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .5, Y: .1}, r.W*.9, accent.Alpha(.07))
		paintCeladonCrackle(pt, r, p, preview)

	case "dunhuang":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .18, Y: .12}, r.W*.8, p.warn.Alpha(.10))
		radial(ui.Point{X: .88, Y: .88}, r.W*.75, accent.Alpha(.10))
		// Mineral-pigment flecks: tiny weathered marks in the mural palette.
		count := 38
		if preview {
			count = 30
		}
		for i := 0; i < count; i++ {
			px := r.X + skinNoise(i*11+201)*r.W
			py := r.Y + skinNoise(i*11+202)*r.H
			rr := float32(.8 + 1.8*skinNoise(i*11+203))
			c := p.route[i%len(p.route)]
			pt.Fill(ui.Rect{X: px - rr, Y: py - rr, W: rr * 2, H: rr * 2}, c.Alpha(.09), rr)
		}

	case "dusk":
		// Indigo overhead sinking into a thin warm horizon.
		pt.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
			{Color: p.paper, At: 0},
			{Color: p.paper2, At: .42},
			{Color: p.paper.Mix(accent, .17), At: .78},
			{Color: p.paper.Mix(accent, .36), At: 1},
		}}, 0)
		radial(ui.Point{X: .5, Y: 1.06}, r.W*.72, accent.Alpha(.22))
		radial(ui.Point{X: .5, Y: .02}, r.W*.8, p.route[0].Alpha(.07))

	case "aurora":
		pt.FillGradient(r, ui.LinearGradient{Angle: 180, From: ui.Hex("#070d1a").Mix(p.paper, .45), To: p.paper2}, 0)
		// Broad curtains of green and violet hanging from the top.
		radial(ui.Point{X: .28, Y: .10}, r.W*.82, accent.Alpha(.24))
		radial(ui.Point{X: .78, Y: .06}, r.W*.9, p.route[1].Alpha(.19))
		radial(ui.Point{X: .58, Y: .30}, r.W*.52, accent.Alpha(.11))
		radial(ui.Point{X: .42, Y: 0}, r.W*.55, p.route[3].Alpha(.09))
		// Stars: quiet pinpoints above the glow.
		stars := 26
		if preview {
			stars = 22
		}
		for i := 0; i < stars; i++ {
			px := r.X + skinNoise(i*13+301)*r.W
			py := r.Y + skinNoise(i*13+302)*r.H*.72
			rr := float32(.55 + 1.0*skinNoise(i*13+303))
			pt.Fill(ui.Rect{X: px - rr, Y: py - rr, W: rr * 2, H: rr * 2}, ui.RGB(232, 241, 251).Alpha(.30+.45*skinNoise(i*13+304)), rr)
		}
		// A few brighter stars with a small cross.
		for i := 0; i < 4; i++ {
			px := r.X + (.12+.76*skinNoise(i*17+351))*r.W
			py := r.Y + (.06+.5*skinNoise(i*17+352))*r.H
			star := ui.RGB(232, 241, 251).Alpha(.62)
			pt.Line(px-3, py, px+3, py, 1, star)
			pt.Line(px, py-3, px, py+3, 1, star)
		}

	case "obsidian":
		pt.Fill(r, p.paper, 0)
		// One ember left in the lower corner.
		radial(ui.Point{X: .9, Y: .96}, r.W*.62, accent.Alpha(.12))
		radial(ui.Point{X: .92, Y: .96}, r.W*.26, accent.Alpha(.10))
		pt.Stroke(insetRect(r, 9, 9), p.ink.Alpha(.06), 2, 1)

	case "riso":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .88, Y: .1}, r.W*.7, accent.Alpha(.12))
		radial(ui.Point{X: .1, Y: .95}, r.W*.65, p.route[0].Alpha(.10))
		paintRisoHalftone(pt, r, p, accent, preview)

	case "mrrobot":
		pt.Fill(r, p.paper, 0)
		radial(ui.Point{X: .5, Y: .1}, r.W*.8, p.glow.Alpha(.10))
		scanlines(3, p.ink.Alpha(.022), 0, r.H)

	case "machine":
		pt.Fill(r, p.paper, 0)
		scanlines(4, p.ink.Alpha(.022), 0, r.H)
		grid := p.ink.Alpha(.04)
		step := float32(44)
		if preview {
			step = 22
		}
		for x := r.X + step/2; x < r.X+r.W; x += step {
			pt.Line(x, r.Y, x, r.Y+r.H, 1, grid)
		}
		for y := r.Y + step/2; y < r.Y+r.H; y += step {
			pt.Line(r.X, y, r.X+r.W, y, 1, grid)
		}
		inset := float32(10)
		arm := float32(12)
		if preview {
			arm = 9
		}
		drawSkinBrackets(pt, insetRect(r, inset, inset), arm, 1.5, accent.Alpha(.75))
		// A small yellow registration square, like a monitor target.
		box := float32(5)
		pt.Fill(ui.Rect{X: r.X + inset + arm + 6, Y: r.Y + inset + arm + 6, W: box, H: box}, accent.Alpha(.75), 0)

	case "samaritan":
		pt.Fill(r, p.paper, 0)
		step := float32(26)
		if preview {
			step = 13
		}
		grid := p.ink.Alpha(.065)
		for x, i := r.X+step/2, 0; x < r.X+r.W; i, x = i+1, x+step {
			pt.Line(x, r.Y, x, r.Y+r.H, 1, grid)
			if i%4 == 1 && preview {
				// Small crosses mark a few intersections.
				for y := r.Y + step/2; y < r.Y+r.H; y += step {
					if int((y-r.Y)/step+float32(i))%3 == 0 {
						pt.Line(x-3, y, x+3, y, 1, accent.Alpha(.42))
						pt.Line(x, y-3, x, y+3, 1, accent.Alpha(.42))
					}
				}
			}
		}
		for y := r.Y + step/2; y < r.Y+r.H; y += step {
			pt.Line(r.X, y, r.X+r.W, y, 1, grid)
		}
		// One red crosshair in the upper right.
		cx, cy := r.X+r.W-r.W*.17, r.Y+r.H*.19
		if preview {
			cx, cy = r.X+r.W*.84, r.Y+r.H*.24
		}
		pt.Line(cx-7, cy, cx+7, cy, 1.3, accent.Alpha(.75))
		pt.Line(cx, cy-7, cx, cy+7, 1.3, accent.Alpha(.75))

	case "christmas":
		paintChristmasBackdrop(pt, r, p, accent, preview)
	}
}

func previewOffset(r ui.Rect, step float32) float32 { return step / 2 }

// skinWash paints a soft radial wash over r, strongest at center.
func skinWash(pt *ui.Painter, r ui.Rect, center ui.Point, radius float32, inner ui.Color) {
	if radius <= 0 || inner.A == 0 {
		return
	}
	pt.FillRadialGradient(r, ui.RadialGradient{
		Stops:  []ui.GradientStop{{Color: inner, At: 0}, {Color: inner.Alpha(.45), At: .48}, {Color: ui.Transparent, At: 1}},
		Center: center, Radius: radius,
	}, 0)
}

func insetRect(r ui.Rect, dx, dy float32) ui.Rect {
	return ui.Rect{X: r.X + dx, Y: r.Y + dy, W: r.W - 2*dx, H: r.H - 2*dy}
}

// drawSkinBrackets draws an L of arm length and width w in each corner of r.
func drawSkinBrackets(pt *ui.Painter, r ui.Rect, arm, w float32, c ui.Color) {
	if r.W <= 0 || r.H <= 0 || c.A == 0 {
		return
	}
	arm = min(arm, min(r.W, r.H)/2)
	for _, x := range []float32{r.X, r.X + r.W - arm} {
		pt.Fill(ui.Rect{X: x, Y: r.Y, W: arm, H: w}, c, 0)
		pt.Fill(ui.Rect{X: x, Y: r.Y + r.H - w, W: arm, H: w}, c, 0)
	}
	for _, y := range []float32{r.Y, r.Y + r.H - arm} {
		pt.Fill(ui.Rect{X: r.X, Y: y, W: w, H: arm}, c, 0)
		pt.Fill(ui.Rect{X: r.X + r.W - w, Y: y, W: w, H: arm}, c, 0)
	}
}

// drawSkinPetal draws one soft sakura petal: a rounded teardrop-like oval.
func drawSkinPetal(pt *ui.Painter, cx, cy, size, angle float32, c ui.Color) {
	pt.Transform(ui.Rotation(angle), cx, cy, func() {
		// The body, a little wider toward the tip.
		pt.Fill(ui.Rect{X: cx - size*.42, Y: cy - size*.72, W: size * .84, H: size * 1.44}, c, size*.42)
		// A paler notch at the tip.
		pt.Fill(ui.Rect{X: cx - size*.11, Y: cy - size*.74, W: size * .22, H: size * .34}, c.Alpha(.55), size*.11)
	})
}

func paintShanshuiRidges(pt *ui.Painter, r ui.Rect, p *skinPalette, preview bool) {
	baseY := r.Y + r.H
	if !preview {
		baseY = r.Y + r.H*1.02
	}
	ridge := func(peaks []float32, height float32, c ui.Color) {
		var path ui.Path
		path.MoveTo(r.X, r.Y+r.H)
		path.LineTo(r.X, baseY-peaks[0]*height)
		for i := 0; i+3 < len(peaks); i += 2 {
			x0 := r.X + peaks[i]*r.W
			y0 := baseY - peaks[i+1]*height
			x1 := r.X + peaks[i+2]*r.W
			y1 := baseY - peaks[i+3]*height
			path.CubeTo(x0+(x1-x0)*.42, y0, x0+(x1-x0)*.30, y1, x1, y1)
		}
		path.LineTo(r.X+r.W, r.Y+r.H).Close()
		pt.FillPath(&path, c)
	}
	// Peaks as (x fraction, height fraction) pairs; three misty depths.
	near := []float32{0, .22, .12, .48, .27, .32, .42, .72, .56, .40, .69, .84, .82, .52, 1, .18}
	mid := []float32{0, .12, .18, .34, .33, .24, .48, .47, .61, .28, .76, .42, .88, .25, 1, .13}
	far := []float32{0, .06, .22, .19, .38, .11, .55, .23, .7, .13, .84, .21, 1, .08}
	ridge(far, r.H*.42, p.ink.Alpha(.035))
	ridge(mid, r.H*.34, p.ink.Alpha(.05))
	ridge(near, r.H*.22, p.ink.Alpha(.075))
	// A vermilion seal, one small square accent like a painter's chop.
	if preview {
		seal := r.W * .085
		sx, sy := r.X+r.W*.885, r.Y+r.H*.17
		pt.Fill(ui.Rect{X: sx, Y: sy, W: seal, H: seal}, p.signal.Alpha(.62), 2)
		pt.Line(sx+seal*.28, sy+seal*.3, sx+seal*.28, sy+seal*.72, 1.4, p.paper.Alpha(.75))
		pt.Line(sx+seal*.28, sy+seal*.3, sx+seal*.72, sy+seal*.3, 1.4, p.paper.Alpha(.75))
		pt.Line(sx+seal*.5, sy+seal*.3, sx+seal*.5, sy+seal*.7, 1.4, p.paper.Alpha(.75))
		pt.Line(sx+seal*.28, sy+seal*.68, sx+seal*.72, sy+seal*.68, 1.4, p.paper.Alpha(.75))
	}
}

func paintCeladonCrackle(pt *ui.Painter, r ui.Rect, p *skinPalette, preview bool) {
	// Fine crazing on the glaze: short branching ink hairlines.
	c := p.ink.Alpha(.055)
	if !preview {
		c = p.ink.Alpha(.035)
	}
	for i := 0; i < 7; i++ {
		x := r.X + skinNoise(i*19+401)*r.W
		y := r.Y + skinNoise(i*19+402)*r.H
		angle := skinNoise(i*19+403) * 6.283
		segs := 3 + int(skinNoise(i*19+404)*3)
		for s := 0; s < segs; s++ {
			step := float32(9 + 22*skinNoise(i*19+410+s))
			angle += (skinNoise(i*19+420+s) - .5) * 1.35
			nx, ny := x+float32(math.Cos(float64(angle)))*step, y+float32(math.Sin(float64(angle)))*step
			// Keep the hairline inside the clipped area.
			pt.Line(x, y, nx, ny, 1, c)
			if s == 1 {
				// One short branch off the main vein.
				ba := angle + .8
				pt.Line(x, y, x+float32(math.Cos(float64(ba)))*step*.55, y+float32(math.Sin(float64(ba)))*step*.55, 1, c)
			}
			x, y = nx, ny
		}
	}
}

func paintRisoHalftone(pt *ui.Painter, r ui.Rect, p *skinPalette, accent ui.Color, preview bool) {
	// A screen-printed halftone: magenta dots drift down from the upper
	// right, risograph blue dots rise from the lower left.
	step := float32(7)
	if !preview {
		step = 10
	}
	cols := int(r.W/step) + 2
	rows := int(r.H/step) + 2
	limit := 4200
	if preview {
		limit = 1200
	}
	drawn := 0
	for j := 0; j <= rows && drawn < limit; j++ {
		for i := 0; i <= cols && drawn < limit; i++ {
			// Stagger alternate rows for a true halftone lattice.
			fx := float32(i) + float32(j%2)*.5
			u, v := fx*step, float32(j)*step
			if u > r.W+step || v > r.H+step {
				continue
			}
			// Magenta density concentrated in the upper-right quadrant.
			du, dv := (u/r.W-.82)/.56, (v/r.H-.12)/.62
			md := 1 - (du*du + dv*dv)
			// Blue density concentrated in the lower-left quadrant.
			bu, bv := (u/r.W-.12)/.58, (v/r.H-.90)/.6
			bd := 1 - (bu*bu + bv*bv)
			// Fade with the distance from the corner so the middle stays calm.
			switch {
			case md > 0:
				rr := step * .36 * sqrt32(md)
				if rr >= .55 {
					pt.Fill(ui.Rect{X: r.X + u - rr, Y: r.Y + v - rr, W: rr * 2, H: rr * 2}, accent.Alpha(.20+.14*md), rr)
					drawn++
				}
			case bd > 0:
				rr := step * .34 * sqrt32(bd)
				if rr >= .55 {
					pt.Fill(ui.Rect{X: r.X + u - rr, Y: r.Y + v - rr, W: rr * 2, H: rr * 2}, p.route[0].Alpha(.17+.12*bd), rr)
					drawn++
				}
			}
		}
	}
}

func sqrt32(v float32) float32 {
	if v <= 0 {
		return 0
	}
	return float32(math.Sqrt(float64(v)))
}

func paintChristmasBackdrop(pt *ui.Painter, r ui.Rect, p *skinPalette, accent ui.Color, preview bool) {
	// Warm hearth light at the top, evergreen paper below.
	pt.Fill(r, p.paper, 0)
	if p.dark {
		skinWash(pt, r, ui.Point{X: .5, Y: 0}, r.W*.95, p.glow.Alpha(.20))
		skinWash(pt, r, ui.Point{X: .15, Y: .25}, r.W*.55, ui.Hex("#ffc45a").Alpha(.07))
		skinWash(pt, r, ui.Point{X: .86, Y: .2}, r.W*.55, p.good.Alpha(.075))
	} else {
		skinWash(pt, r, ui.Point{X: .5, Y: 0}, r.W*.9, p.warn.Alpha(.10))
		skinWash(pt, r, ui.Point{X: .88, Y: .15}, r.W*.6, p.good.Alpha(.07))
	}
	// Snow specks: denser near the top, like the first snowfall.
	n := 28
	if preview {
		n = 24
	}
	snow := p.ink.Alpha(.22)
	if p.dark {
		snow = ui.Hex("#fbf2df").Alpha(.36)
	}
	for i := 0; i < n; i++ {
		px := r.X + skinNoise(i*23+501)*r.W
		py := r.Y + skinNoise(i*23+502)*r.H
		rr := float32(.65 + 1.4*skinNoise(i*23+503))
		pt.Fill(ui.Rect{X: px - rr, Y: py - rr, W: rr * 2, H: rr * 2}, snow, rr)
	}
	// A garland swag across the top with coloured bulbs.
	if r.W < 120 {
		return
	}
	bulbs := int(r.W / 26)
	if preview {
		bulbs = 9
	}
	if bulbs < 5 {
		bulbs = 5
	}
	if bulbs > 44 {
		bulbs = 44
	}
	sag := r.W * .045
	if sag > 22 {
		sag = 22
	}
	top := r.Y + 5
	bulbAt := func(t float32) (float32, float32) {
		return r.X + r.W*t, top + sag*4*t*(1-t)
	}
	var wire ui.Path
	x0, y0 := bulbAt(0)
	wire.MoveTo(x0, y0)
	for i := 1; i <= 24; i++ {
		x, y := bulbAt(float32(i) / 24)
		if i == 1 {
			wire.LineTo(x, y)
		} else {
			// Smooth enough with short straight segments for a thin cable.
			wire.LineTo(x, y)
		}
	}
	pt.StrokePath(&wire, 1.2, p.ink.Alpha(.32))
	colors := []ui.Color{accent, p.warn, p.good, p.route[1], accent, p.route[0]}
	for i := 0; i < bulbs; i++ {
		t := (float32(i) + .5) / float32(bulbs)
		x, y := bulbAt(t)
		c := colors[i%len(colors)]
		// Socket, then the glowing bulb.
		pt.Fill(ui.Rect{X: x - 1.8, Y: y - 1, W: 3.6, H: 3.4}, p.mute.Alpha(.75), 1)
		if p.dark {
			radialAt(pt, x, y+4.5, 8, c.Alpha(.22))
		}
		by := y + 2
		pt.Fill(ui.Rect{X: x - 2.9, Y: by, W: 5.8, H: 7.2}, c, 2.9)
		pt.Fill(ui.Rect{X: x - 1.6, Y: by + .9, W: 1.3, H: 2.2}, ui.RGB(255, 255, 255).Alpha(.55), .65)
	}
}

// radialAt paints a radial wash limited to a small square around x,y.
func radialAt(pt *ui.Painter, x, y, radius float32, c ui.Color) {
	r := ui.Rect{X: x - radius, Y: y - radius, W: radius * 2, H: radius * 2}
	pt.FillRadialGradient(r, ui.RadialGradient{
		Stops:  []ui.GradientStop{{Color: c, At: 0}, {Color: ui.Transparent, At: 1}},
		Center: ui.Point{X: .5, Y: .5}, Radius: radius,
	}, 0)
}
