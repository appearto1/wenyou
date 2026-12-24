package main

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
	"mtsec/link/internal/store"
)

// palette implements the two approved flagship visual systems:
//   - Dark  (Default): 方案 B · 曜石琥珀磨砂风 (Obsidian Velvet & Warm Champagne-Amber Glass)
//   - Light (Toggle) : 方案 A · 极简暖瓷琉璃风 (Warm Porcelain & Frosted Silk)
type palette struct {
	dark bool

	canvas        ui.Color
	sidebarBg     ui.Color
	sidebarBorder ui.Color
	titlebarBg    ui.Color

	cardBg     ui.Color
	cardBorder ui.Color
	cardShadow ui.Color
	wellBg     ui.Color
	wellBorder ui.Color
	hoverBg    ui.Color
	activeNav  ui.Color

	ink      ui.Color
	inkSub   ui.Color
	inkMuted ui.Color
	hairline ui.Color

	// Primary brand accent: Warm Champagne Gold in Dark, Deep Obsidian/Indigo in Light
	primaryBg     ui.Color
	primaryBgTo   ui.Color
	primaryText   ui.Color
	primaryShadow ui.Color

	// Restrained semantic tones (never garish neon!)
	accent      ui.Color
	accentBg    ui.Color
	accentInk   ui.Color
	emerald     ui.Color
	emeraldBg   ui.Color
	emeraldInk  ui.Color
	amber       ui.Color
	amberBg     ui.Color
	amberInk    ui.Color
	rose        ui.Color
	roseBg      ui.Color
	roseInk     ui.Color
	indigo      ui.Color
	indigoBg    ui.Color
	indigoInk   ui.Color
	neutralTile ui.Color
}

func owlayPalette(dark bool) palette {
	if dark {
		return palette{
			dark:          true,
			canvas:        ui.Hex("#0d0e12"),
			sidebarBg:     ui.Hex("#111218"),
			sidebarBorder: ui.RGBA(255, 255, 255, 0.065),
			titlebarBg:    ui.Transparent,

			cardBg:     ui.Hex("#14161d"),
			cardBorder: ui.RGBA(255, 255, 255, 0.075),
			cardShadow: ui.RGBA(0, 0, 0, 0.36),
			wellBg:     ui.Hex("#1a1d26"),
			wellBorder: ui.RGBA(255, 255, 255, 0.085),
			hoverBg:    ui.RGBA(255, 255, 255, 0.055),
			activeNav:  ui.RGBA(255, 255, 255, 0.075),

			ink:      ui.Hex("#f3f4f7"),
			inkSub:   ui.Hex("#c4c7d0"),
			inkMuted: ui.Hex("#7d8290"),
			hairline: ui.RGBA(255, 255, 255, 0.065),

			// Signature Warm Champagne Gold CTA (方案 B)
			primaryBg:     ui.Hex("#edd0a3"),
			primaryBgTo:   ui.Hex("#d7b27b"),
			primaryText:   ui.Hex("#141417"),
			primaryShadow: ui.RGBA(232, 189, 122, 0.22),

			accent:      ui.Hex("#e5be82"),
			accentBg:    ui.RGBA(229, 190, 130, 0.14),
			accentInk:   ui.Hex("#f0cf9b"),
			emerald:     ui.Hex("#4ade80"),
			emeraldBg:   ui.RGBA(74, 222, 128, 0.12),
			emeraldInk:  ui.Hex("#6ee7b7"),
			amber:       ui.Hex("#eab354"),
			amberBg:     ui.RGBA(234, 179, 84, 0.14),
			amberInk:    ui.Hex("#f5c97a"),
			rose:        ui.Hex("#e86a6a"),
			roseBg:      ui.RGBA(232, 106, 106, 0.14),
			roseInk:     ui.Hex("#f49090"),
			indigo:      ui.Hex("#8ba8f8"),
			indigoBg:    ui.RGBA(139, 168, 248, 0.13),
			indigoInk:   ui.Hex("#b4c6fc"),
			neutralTile: ui.RGBA(255, 255, 255, 0.055),
		}
	}
	return palette{
		dark:          false,
		canvas:        ui.Hex("#f7f7f9"),
		sidebarBg:     ui.Hex("#f1f2f5"),
		sidebarBorder: ui.RGBA(15, 23, 42, 0.065),
		titlebarBg:    ui.Transparent,

		cardBg:     ui.Hex("#ffffff"),
		cardBorder: ui.RGBA(15, 23, 42, 0.065),
		cardShadow: ui.RGBA(15, 23, 42, 0.042),
		wellBg:     ui.Hex("#f4f5f7"),
		wellBorder: ui.RGBA(15, 23, 42, 0.085),
		hoverBg:    ui.RGBA(15, 23, 42, 0.04),
		activeNav:  ui.Hex("#ffffff"),

		ink:      ui.Hex("#141417"),
		inkSub:   ui.Hex("#4b505c"),
		inkMuted: ui.Hex("#828794"),
		hairline: ui.RGBA(15, 23, 42, 0.06),

		// Signature Deep Obsidian Ink CTA (方案 A)
		primaryBg:     ui.Hex("#1c1d22"),
		primaryBgTo:   ui.Hex("#111216"),
		primaryText:   ui.Hex("#ffffff"),
		primaryShadow: ui.RGBA(15, 23, 42, 0.14),

		accent:      ui.Hex("#4f46e5"),
		accentBg:    ui.Hex("#eef2ff"),
		accentInk:   ui.Hex("#4338ca"),
		emerald:     ui.Hex("#16a34a"),
		emeraldBg:   ui.Hex("#ecfdf3"),
		emeraldInk:  ui.Hex("#15803d"),
		amber:       ui.Hex("#d97706"),
		amberBg:     ui.Hex("#fffbeb"),
		amberInk:    ui.Hex("#b45309"),
		rose:        ui.Hex("#e11d48"),
		roseBg:      ui.Hex("#fff1f2"),
		roseInk:     ui.Hex("#be123c"),
		indigo:      ui.Hex("#4f46e5"),
		indigoBg:    ui.Hex("#eef2ff"),
		indigoInk:   ui.Hex("#4338ca"),
		neutralTile: ui.Hex("#f3f4f6"),
	}
}

// pill renders a delicate restrained status capsule.
func pill(c *ui.Context, key, text string, bg, fg ui.Color) ui.Element {
	return ui.Row(c.Key(key)).Padding(3, 8).Radius(999).AlignItems(ui.Center).
		Background(bg).Children(func() {
		ui.Text(c, text).FontSize(11).FontWeight(500).TextColor(fg).SingleLine()
	})
}

// iconTile renders a calm monochrome/neutral icon container (no rainbow icon soup).
func iconTile(c *ui.Context, key string, icon *ui.SVG, size float32, bg, fg ui.Color) ui.Element {
	return ui.Row(c.Key(key)).Size(size, size).Radius(size * 0.28).Center().
		Background(bg).Children(func() {
		ui.Icon(c, icon).Size(size*0.48, size*0.48).TextColor(fg)
	})
}

// monogramTile renders a refined architectural monogram badge for Coding Agents / Accounts.
func monogramTile(c *ui.Context, key, letters string, from, to ui.Color) ui.Element {
	return ui.Row(c.Key(key)).Size(36, 36).Radius(10).Center().
		LinearGradient(ui.LinearGradient{From: from, To: to, Angle: 140, Oklab: true}).
		Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.18)).Children(func() {
		ui.Text(c, letters).FontSize(12.5).FontWeight(700).TextColor(ui.RGB(255, 255, 255)).SingleLine()
	})
}

// elevatedCard renders a sleek smoked-glass (dark) or porcelain-white (light) Bento card.
func elevatedCard(c *ui.Context, p palette, key string, padV, padH float32, fn func()) ui.Element {
	return ui.Column(c.Key(key)).AlignSelf(ui.Stretch).Padding(padV, padH).Gap(13).Radius(14).
		Background(p.cardBg).Border(1, p.cardBorder).
		Shadow(0, 4, 16, 0, p.cardShadow).Children(fn)
}

// sectionHeading renders a calm typographic canvas heading.
func sectionHeading(c *ui.Context, p palette, title, subtitle string, right func()) {
	ui.Row(c).AlignSelf(ui.Stretch).Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(p.ink)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(11.5).TextColor(p.inkMuted)
			}
		})
		if right != nil {
			right()
		}
	})
}

// primaryBtn renders the signature CTA: Warm Champagne Gold in Dark Mode (方案 B), Deep Obsidian Ink in Light Mode (方案 A).
func primaryBtn(c *ui.Context, p palette, key string, icon *ui.SVG, label string, disabled bool) ui.Element {
	el := ui.Row(c.Key(key)).Padding(7, 14).Gap(6).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Disabled(disabled).
		LinearGradient(ui.LinearGradient{From: p.primaryBg, To: p.primaryBgTo, Angle: 180, Oklab: true}).
		Shadow(0, 2, 10, 0, p.primaryShadow)
	if el.Hovered() && !disabled {
		if p.dark {
			el.Background(ui.Hex("#f3dbb2"))
		} else {
			el.Background(ui.Hex("#2b2d35"))
		}
	}
	el.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(p.primaryText)
		}
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.primaryText).SingleLine()
	})
	return el
}

// ghostBtn renders a refined smoked-glass (dark) or crisp white-bordered (light) secondary button.
func ghostBtn(c *ui.Context, p palette, key string, icon *ui.SVG, label string, tooltip string) ui.Element {
	bg := p.wellBg
	if !p.dark {
		bg = p.cardBg
	}
	el := ui.Row(c.Key(key)).Padding(6, 12).Gap(6).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Tooltip(tooltip).Border(1, p.wellBorder).Background(bg)
	if el.Hovered() {
		el.Background(p.hoverBg)
	}
	el.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(p.inkSub)
		}
		if label != "" {
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.inkSub).SingleLine()
		}
	})
	return el
}

// softDangerBtn renders a restrained coral-rose destructive action.
func softDangerBtn(c *ui.Context, p palette, key string, icon *ui.SVG, label string, disabled bool) ui.Element {
	el := ui.Row(c.Key(key)).Padding(6, 11).Gap(5).Radius(8).AlignItems(ui.Center).
		Cursor(ui.CursorPointer).Disabled(disabled).
		Background(p.roseBg).Border(1, ui.RGBA(232, 106, 106, 0.22))
	if el.Hovered() && !disabled {
		el.Background(ui.RGBA(232, 106, 106, 0.24))
	}
	el.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Size(13, 13).TextColor(p.roseInk)
		}
		if label != "" {
			ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(p.roseInk).SingleLine()
		}
	})
	return el
}

// quotaBar draws an ultra-sleek rounded progress bar matching 方案 B (gold/sage/coral) & 方案 A (indigo/emerald/coral).
func quotaBar(c *ui.Context, p palette, key string, ratio float64, height float32, tone string) {
	if ratio < 0 {
		ratio = 0
	}
	if ratio > 1 {
		ratio = 1
	}
	el := ui.Box(c.Key(key)).AlignSelf(ui.Stretch).Height(height).Radius(height / 2)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		trackCol := ui.Hex("#e8eaef")
		if p.dark {
			trackCol = ui.RGBA(255, 255, 255, 0.08)
		}
		rad := r.H / 2
		pt.Fill(r, trackCol, rad)
		if ratio <= 0.002 {
			return
		}
		fillW := max(r.H, r.W*float32(ratio))
		if fillW > r.W {
			fillW = r.W
		}
		var fromC, toC ui.Color
		switch {
		case ratio <= 0.15 || tone == "coral":
			fromC, toC = ui.Hex("#e86a6a"), ui.Hex("#d45353")
		case tone == "emerald":
			fromC, toC = ui.Hex("#4ade80"), ui.Hex("#22c55e")
		case !p.dark:
			fromC, toC = ui.Hex("#6366f1"), ui.Hex("#4f46e5")
		default:
			fromC, toC = ui.Hex("#edd0a3"), ui.Hex("#cf9f58")
		}
		pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}, ui.LinearGradient{
			From:  fromC,
			To:    toC,
			Angle: 90,
			Oklab: true,
		}, rad)
	})
}

// sparklineCanvas paints a sleek GPU micro-sparkline chart with subtle translucent fill & glowing node
// (modeled directly on 方案 B's Bento KPI cards).
func sparklineCanvas(c *ui.Context, p palette, key string, samples []float64, lineCol ui.Color, showNode bool) {
	el := ui.Box(c.Key(key)).AlignSelf(ui.Stretch).Height(28)
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		if len(samples) < 2 || r.W < 12 || r.H < 8 {
			return
		}
		minV, maxV := samples[0], samples[0]
		for _, v := range samples {
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		span := maxV - minV
		if span < 0.001 {
			span = 1
		}
		padY := float32(4)
		usableH := max(float32(4), r.H-padY*2)
		stepX := r.W / float32(len(samples)-1)

		pts := make([][2]float32, len(samples))
		for i, v := range samples {
			norm := float32((v - minV) / span)
			pts[i] = [2]float32{r.X + float32(i)*stepX, r.Y + padY + usableH*(1-norm)}
		}

		// Soft gradient area beneath curve
		var area ui.Path
		area.MoveTo(pts[0][0], r.Y+r.H)
		area.LineTo(pts[0][0], pts[0][1])
		for i := 1; i < len(pts); i++ {
			mx := (pts[i-1][0] + pts[i][0]) * 0.5
			area.CubeTo(mx, pts[i-1][1], mx, pts[i][1], pts[i][0], pts[i][1])
		}
		area.LineTo(pts[len(pts)-1][0], r.Y+r.H)
		area.Close()
		topFill := lineCol
		topFill.A = 46
		if !p.dark {
			topFill.A = 32
		}
		pt.FillPathGradient(&area, ui.LinearGradient{
			From:  topFill,
			To:    ui.Transparent,
			Angle: 180,
		})

		// Crisp smooth sparkline stroke
		var curve ui.Path
		curve.MoveTo(pts[0][0], pts[0][1])
		for i := 1; i < len(pts); i++ {
			mx := (pts[i-1][0] + pts[i][0]) * 0.5
			curve.CubeTo(mx, pts[i-1][1], mx, pts[i][1], pts[i][0], pts[i][1])
		}
		pt.StrokePath(&curve, 1.5, lineCol)

		if showNode {
			peakIdx := len(pts) * 3 / 4
			px, py := pts[peakIdx][0], pts[peakIdx][1]
			glow := lineCol
			glow.A = 70
			pt.Fill(ui.Rect{X: px - 5.5, Y: py - 5.5, W: 11, H: 11}, glow, 5.5)
			pt.Fill(ui.Rect{X: px - 2.5, Y: py - 2.5, W: 5, H: 5}, lineCol, 2.5)
		}
	})
}

// evalCubic evaluates a cubic Bezier curve at parameter t in [0, 1].
func evalCubic(x0, y0, cx1, cy1, cx2, cy2, x1, y1, t float32) (float32, float32) {
	u := 1 - t
	tt := t * t
	uu := u * u
	uuu := uu * u
	ttt := tt * t
	x := uuu*x0 + 3*uu*t*cx1 + 3*u*tt*cx2 + ttt*x1
	y := uuu*y0 + 3*uu*t*cy1 + 3*u*tt*cy2 + ttt*y1
	return x, y
}

// topologyCanvas paints the signature dual-theme optical routing schematic directly from the approved mockups:
//   - Dark  (方案 B): Warm champagne-gold & ice-blue luminous Bezier curves on smoked obsidian glass
//   - Light (方案 A): Delicate lavender-silver minimal Bezier curves on airy frosted pearl white
func (a *linkApp) topologyCanvas(c *ui.Context, p palette) {
	canvas := ui.Box(c.Key("hero-topology")).Size(392, 134).Radius(13)
	phase := canvas.Loop("topo-flow", 3000*time.Millisecond, ui.Linear)

	mode := a.snap.Mode
	localActive := mode == store.ModeLocal || mode == store.ModeHybrid
	cloudActive := mode == store.ModeCloud || mode == store.ModeHybrid
	shareActive := a.sharing.Running

	canvas.Draw(func(pt *ui.Painter, r ui.Rect) {
		if !p.dark {
			// Light porcelain subtle inset stage (方案 A)
			pt.Fill(r, ui.Hex("#fafafd"), 13)
			pt.Stroke(r, ui.RGBA(15, 23, 42, 0.06), 13, 1)
		}

		leftX := r.X + 10
		leftW := float32(98)
		midCX := r.X + r.W*0.50
		midCY := r.Y + r.H*0.50
		rightW := float32(84)
		rightX := r.X + r.W - rightW - 10

		var railIn, railLocal, railCloud, railShare, railDim ui.Color
		var dotIn, dotLocal, dotCloud, dotShare ui.Color
		if p.dark {
			railIn = ui.RGBA(232, 192, 128, 0.72)
			railLocal = ui.RGBA(232, 192, 128, 0.78)
			railCloud = ui.RGBA(130, 178, 248, 0.78)
			railShare = ui.RGBA(139, 168, 248, 0.68)
			railDim = ui.RGBA(255, 255, 255, 0.14)
			dotIn = ui.Hex("#f6dfb6")
			dotLocal = ui.Hex("#f6dfb6")
			dotCloud = ui.Hex("#c4dcff")
			dotShare = ui.Hex("#c4dcff")
		} else {
			railIn = ui.RGBA(120, 126, 160, 0.42)
			railLocal = ui.RGBA(99, 102, 241, 0.52)
			railCloud = ui.RGBA(99, 102, 241, 0.48)
			railShare = ui.RGBA(99, 102, 241, 0.44)
			railDim = ui.RGBA(15, 23, 42, 0.11)
			dotIn = ui.Hex("#6366f1")
			dotLocal = ui.Hex("#4f46e5")
			dotCloud = ui.Hex("#6366f1")
			dotShare = ui.Hex("#6366f1")
		}

		drawCurve := func(x0, y0, x1, y1 float32, lineCol, dotCol ui.Color, active bool, t float32) {
			mx := (x0 + x1) * 0.5
			var path ui.Path
			path.MoveTo(x0, y0)
			path.CubeTo(mx, y0, mx, y1, x1, y1)
			cStroke := railDim
			if active {
				cStroke = lineCol
			}
			pt.StrokePath(&path, 1.45, cStroke)
			if active {
				px, py := evalCubic(x0, y0, mx, y0, mx, y1, x1, y1, t)
				glow := lineCol
				glow.A = 80
				pt.Fill(ui.Rect{X: px - 4, Y: py - 4, W: 8, H: 8}, glow, 4)
				pt.Fill(ui.Rect{X: px - 2, Y: py - 2, W: 4, H: 4}, dotCol, 2)
			}
		}

		// Left curves converging gracefully into center Owl Hub
		inStartX := leftX + leftW
		drawCurve(inStartX, midCY, midCX-28, midCY, railIn, dotIn, true, phase)
		// Subtle decorative secondary input tendrils in Dark Mode matching 方案 B
		if p.dark {
			drawCurve(inStartX-26, r.Y+30, midCX-28, midCY, ui.RGBA(232, 192, 128, 0.45), dotIn, true, float32(math.Mod(float64(phase)+0.35, 1.0)))
			drawCurve(inStartX-26, r.Y+104, midCX-28, midCY, ui.RGBA(232, 192, 128, 0.45), dotIn, true, float32(math.Mod(float64(phase)+0.7, 1.0)))
			pt.Fill(ui.Rect{X: inStartX - 29, Y: r.Y + 27, W: 6, H: 6}, ui.Hex("#e8c389"), 3)
			pt.Fill(ui.Rect{X: inStartX - 29, Y: r.Y + 101, W: 6, H: 6}, ui.Hex("#e8c389"), 3)
		}

		// Right curves fanning out to Local / Cloud / P2P
		outNodes := []struct {
			y      float32
			label  string
			active bool
			col    ui.Color
			dot    ui.Color
		}{
			{r.Y + 28, "Local", localActive, railLocal, dotLocal},
			{r.Y + 67, "Cloud", cloudActive, railCloud, dotCloud},
			{r.Y + 106, "P2P", shareActive, railShare, dotShare},
		}
		for i, nd := range outNodes {
			t := float32(math.Mod(float64(phase)+float64(i)*0.33, 1.0))
			drawCurve(midCX+28, midCY, rightX, nd.y, nd.col, nd.dot, nd.active, t)
		}

		// Draw Left Capsule ("Coding Agents")
		drawCapsule := func(x, cy, w, h float32, label string, active bool, dotColor ui.Color) {
			box := ui.Rect{X: x, Y: cy - h/2, W: w, H: h}
			if p.dark {
				fill := ui.RGBA(26, 29, 38, 0.92)
				stroke := ui.RGBA(255, 255, 255, 0.11)
				txt := ui.Hex("#d4d7e0")
				if active {
					stroke = ui.RGBA(255, 255, 255, 0.18)
					txt = ui.Hex("#f3f4f7")
				}
				pt.Fill(box, fill, 9)
				pt.Stroke(box, stroke, 9, 1)
				pt.Fill(ui.Rect{X: box.X + 10, Y: cy - 3, W: 6, H: 6}, dotColor, 3)
				pt.Text(box.X+22, box.Y+7.5, label, 11, txt)
			} else {
				fill := ui.Hex("#ffffff")
				stroke := ui.RGBA(15, 23, 42, 0.09)
				txt := ui.Hex("#64748b")
				if active {
					txt = ui.Hex("#141417")
				}
				pt.Shadow(box, 9, 0, 2, 6, 0, ui.RGBA(15, 23, 42, 0.04))
				pt.Fill(box, fill, 9)
				pt.Stroke(box, stroke, 9, 1)
				pt.Fill(ui.Rect{X: box.X + 10, Y: cy - 3, W: 6, H: 6}, dotColor, 3)
				pt.Text(box.X+22, box.Y+7.5, label, 11, txt)
			}
		}

		drawCapsule(leftX, midCY, leftW, 28, "Agents", true, dotIn)
		for _, nd := range outNodes {
			dc := railDim
			if nd.active {
				dc = nd.dot
			}
			drawCapsule(rightX, nd.y, rightW, 28, nd.label, nd.active, dc)
		}

		// Center Glowing Owl Hub
		if p.dark {
			glowR := float32(34 + 3*math.Sin(float64(phase)*2*math.Pi))
			pt.FillRadialGradient(
				ui.Rect{X: midCX - glowR, Y: midCY - glowR, W: glowR * 2, H: glowR * 2},
				ui.RadialGradient{
					Stops: []ui.GradientStop{
						{Color: ui.RGBA(232, 188, 118, 0.34), At: 0},
						{Color: ui.Transparent, At: 1},
					},
				}, glowR)
			hub := ui.Rect{X: midCX - 25, Y: midCY - 25, W: 50, H: 50}
			pt.Fill(hub, ui.Hex("#191c25"), 13)
			pt.Stroke(hub, ui.RGBA(234, 193, 128, 0.55), 13, 1.3)
			pt.Image(owlayOwlSVG, ui.Rect{X: midCX - 18, Y: midCY - 18, W: 36, H: 36}, ui.Contain)
		} else {
			hub := ui.Rect{X: midCX - 25, Y: midCY - 25, W: 50, H: 50}
			pt.Shadow(hub, 13, 0, 4, 14, 0, ui.RGBA(15, 23, 42, 0.08))
			pt.Fill(hub, ui.Hex("#ffffff"), 13)
			pt.Stroke(hub, ui.RGBA(15, 23, 42, 0.08), 13, 1)
			pt.Image(owlayOwlSVG, ui.Rect{X: midCX - 18, Y: midCY - 18, W: 36, H: 36}, ui.Contain)
		}
	})
}

// statusDot renders a gentle glowing live status indicator dot.
func statusDot(c *ui.Context, key string, col ui.Color, pulse bool) {
	el := ui.Box(c.Key(key)).Size(10, 10)
	phase := float32(0.5)
	if pulse {
		phase = el.Loop("dot-"+key, 2400*time.Millisecond, ui.EaseInOut)
	}
	el.Draw(func(pt *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		if pulse {
			halo := float32(3.5 + 1.6*math.Sin(float64(phase)*math.Pi))
			haloCol := col
			haloCol.A = uint8(50 + 40*math.Sin(float64(phase)*math.Pi))
			pt.Fill(ui.Rect{X: cx - halo, Y: cy - halo, W: halo * 2, H: halo * 2}, haloCol, halo)
		}
		pt.Fill(ui.Rect{X: cx - 3, Y: cy - 3, W: 6, H: 6}, col, 3)
	})
}
