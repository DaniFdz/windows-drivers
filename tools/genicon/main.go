// Command genicon renders windows-drivers' application icon (assets/icon.ico) from
// signed-distance shapes, with supersampled antialiasing. No external assets.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

var sizes = []int{16, 24, 32, 48, 64, 128, 256}

func main() {
	out := "assets/icon.ico"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	var frames [][]byte
	for _, sz := range sizes {
		img := render(sz)
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			panic(err)
		}
		frames = append(frames, b.Bytes())
	}
	// ICONDIR + entries + PNG payloads.
	var ico bytes.Buffer
	binary.Write(&ico, binary.LittleEndian, uint16(0))
	binary.Write(&ico, binary.LittleEndian, uint16(1))
	binary.Write(&ico, binary.LittleEndian, uint16(len(sizes)))
	offset := 6 + 16*len(sizes)
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		ico.WriteByte(dim)
		ico.WriteByte(dim)
		ico.WriteByte(0)
		ico.WriteByte(0)
		binary.Write(&ico, binary.LittleEndian, uint16(1))
		binary.Write(&ico, binary.LittleEndian, uint16(32))
		binary.Write(&ico, binary.LittleEndian, uint32(len(frames[i])))
		binary.Write(&ico, binary.LittleEndian, uint32(offset))
		offset += len(frames[i])
	}
	for _, f := range frames {
		ico.Write(f)
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		panic(err)
	}
	if err := os.WriteFile(out, ico.Bytes(), 0o644); err != nil {
		panic(err)
	}
	// Also emit a preview PNG of the 256 frame for review.
	if err := os.WriteFile(filepath.Join(filepath.Dir(out), "icon-preview.png"), frames[len(frames)-1], 0o644); err != nil {
		panic(err)
	}
}

type vec struct{ x, y float64 }

func (a vec) add(b vec) vec     { return vec{a.x + b.x, a.y + b.y} }
func (a vec) sub(b vec) vec     { return vec{a.x - b.x, a.y - b.y} }
func (a vec) mul(s float64) vec { return vec{a.x * s, a.y * s} }
func (a vec) dot(b vec) float64 { return a.x*b.x + a.y*b.y }
func (a vec) length() float64   { return math.Hypot(a.x, a.y) }

// sdfRoundRect is negative inside a rounded rectangle centred at the origin.
func sdfRoundRect(p, half vec, r float64) float64 {
	q := vec{math.Abs(p.x) - (half.x - r), math.Abs(p.y) - (half.y - r)}
	outside := vec{math.Max(q.x, 0), math.Max(q.y, 0)}.length()
	inside := math.Min(math.Max(q.x, q.y), 0)
	return outside + inside - r
}

// sdfSegment is the distance to a line segment (round caps).
func sdfSegment(p, a, b vec) float64 {
	pa, ba := p.sub(a), b.sub(a)
	h := clamp(pa.dot(ba)/ba.dot(ba), 0, 1)
	return pa.sub(ba.mul(h)).length()
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func smoothstep(edge0, edge1, x float64) float64 {
	t := clamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3 - 2*t)
}

// coverage converts a signed distance (negative inside) to antialiased coverage.
func coverage(d, px float64) float64 {
	// px is the size of one sample in normalized units
	return clamp(0.5-d/px, 0, 1)
}

func mix(a, b float64, t float64) float64 { return a + (b-a)*t }

// render draws the icon at size sz×sz using 4×4 supersampling.
func render(sz int) *image.NRGBA {
	const ss = 4
	img := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	const halfLogo = 0.5
	const corner = 0.23
	lensC := vec{-0.055, -0.06}
	lensR := 0.205
	ringW := 0.058
	handleA := lensC.add(vec{0.7071, 0.7071}.mul(lensR))
	handleB := vec{0.295, 0.30}
	handleW := 0.082
	// Check mark points relative to the lens centre.
	chk := [3]vec{lensC.add(vec{-0.088, 0.012}), lensC.add(vec{-0.025, 0.075}), lensC.add(vec{0.093, -0.058})}
	chkW := 0.052

	for py := 0; py < sz; py++ {
		for px := 0; px < sz; px++ {
			var rAcc, gAcc, bAcc, aAcc float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					fx := (float64(px) + (float64(sx)+0.5)/ss) / float64(sz)
					fy := (float64(py) + (float64(sy)+0.5)/ss) / float64(sz)
					p := vec{fx - 0.5, fy - 0.5}
					sample := float64(1) / (float64(sz) * ss)

					// Rounded-square body.
					dBody := sdfRoundRect(p, vec{halfLogo, halfLogo}, corner)
					body := coverage(dBody, sample)
					if body <= 0 {
						continue
					}

					// Diagonal gradient: light upper-left → deep blue lower-right.
					t := clamp((fx*0.55+fy*0.75-0.15)/0.95, 0, 1)
					r := mix(0x1A, 0x0A, t) / 255
					g := mix(0x86, 0x4A, t) / 255
					b := mix(0xDE, 0x8B, t) / 255
					// Soft top-edge highlight.
					hl := smoothstep(0.05, -0.32, p.y) * 0.07
					r = mix(r, 1, hl)
					g = mix(g, 1, hl)
					b = mix(b, 1, hl)

					// Glyph distance (negative inside white paint).
					dRing := math.Abs(p.sub(lensC).length()-lensR) - ringW/2
					dHandle := sdfSegment(p, handleA, handleB) - handleW/2
					dCheck := math.Min(sdfSegment(p, chk[0], chk[1]), sdfSegment(p, chk[1], chk[2])) - chkW/2
					dGlyph := math.Min(dRing, math.Min(dHandle, dCheck))
					// Soft drop shadow under the glyph.
					ps := p.sub(vec{0, 0.022})
					dRingS := math.Abs(ps.sub(lensC).length()-lensR) - ringW/2
					dHandleS := sdfSegment(ps, handleA, handleB) - handleW/2
					dCheckS := math.Min(sdfSegment(ps, chk[0], chk[1]), sdfSegment(ps, chk[1], chk[2])) - chkW/2
					dShadow := math.Min(dRingS, math.Min(dHandleS, dCheckS))

					sh := coverage(dShadow, sample) * 0.28
					r = mix(r, 0.02, sh)
					g = mix(g, 0.10, sh)
					b = mix(b, 0.22, sh)

					gl := coverage(dGlyph, sample)
					r = mix(r, 1, gl)
					g = mix(g, 1, gl)
					b = mix(b, 1, gl)

					rAcc += r * body
					gAcc += g * body
					bAcc += b * body
					aAcc += body
				}
			}
			n := float64(ss * ss)
			a := aAcc / n
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{
					R: uint8(clamp(rAcc/aAcc, 0, 1) * 255),
					G: uint8(clamp(gAcc/aAcc, 0, 1) * 255),
					B: uint8(clamp(bAcc/aAcc, 0, 1) * 255),
					A: uint8(clamp(a, 0, 1) * 255),
				})
			}
		}
	}
	return img
}
