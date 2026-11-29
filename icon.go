package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"
	"strings"
	"sync"
)

type tempoPalette struct {
	base      [3]float64
	highlight [3]float64
	shadow    [3]float64
}

var (
	iconCacheMu sync.RWMutex
	iconCache   = make(map[string][]byte)
)

// paletteForColor retourne la palette RGB associée à une couleur Tempo.
func paletteForColor(name string) tempoPalette {
	switch strings.ToUpper(strings.TrimSpace(name)) {
	case "BLEU":
		return tempoPalette{
			base:      [3]float64{59, 102, 245},
			highlight: [3]float64{118, 155, 255},
			shadow:    [3]float64{28, 58, 182},
		}
	case "BLANC":
		return tempoPalette{
			base:      [3]float64{252, 252, 252},
			highlight: [3]float64{255, 255, 255},
			shadow:    [3]float64{182, 188, 198},
		}
	case "ROUGE":
		return tempoPalette{
			base:      [3]float64{234, 62, 62},
			highlight: [3]float64{255, 120, 114},
			shadow:    [3]float64{168, 24, 24},
		}
	default:
		// Gris ardoise pour INCONNU / ERREUR, distinct du BLANC.
		return tempoPalette{
			base:      [3]float64{108, 116, 128},
			highlight: [3]float64{144, 152, 164},
			shadow:    [3]float64{68, 74, 84},
		}
	}
}

// getSystrayIcon retourne (avec mise en cache) l'icône systray encodée pour l'OS courant.
func getSystrayIcon(todayColor, tomorrowColor string) []byte {
	key := strings.ToUpper(strings.TrimSpace(todayColor)) + "|" + strings.ToUpper(strings.TrimSpace(tomorrowColor))

	iconCacheMu.RLock()
	if cached, ok := iconCache[key]; ok {
		iconCacheMu.RUnlock()
		return cached
	}
	iconCacheMu.RUnlock()

	data := generateSystrayIconForOS(runtime.GOOS, todayColor, tomorrowColor)
	if len(data) == 0 {
		return nil
	}

	iconCacheMu.Lock()
	iconCache[key] = data
	iconCacheMu.Unlock()
	return data
}

// generateSystrayIconForOS génère les octets d'icône (.ico sur Windows, .png ailleurs).
func generateSystrayIconForOS(goos, todayColor, tomorrowColor string) []byte {
	if goos == "windows" {
		sizes := []int{16, 20, 24, 32, 48, 64}
		imgs := make([]*image.NRGBA, 0, len(sizes))
		for _, sz := range sizes {
			imgs = append(imgs, renderTempoIcon(sz, todayColor, tomorrowColor))
		}
		return encodeICO(imgs)
	}

	img := renderTempoIcon(96, todayColor, tomorrowColor)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// renderTempoIcon dessine l'icône carrée avec la pastille d'aujourd'hui et le badge de demain.
func renderTempoIcon(size int, todayColor, tomorrowColor string) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if size <= 0 {
		return img
	}

	todayPal := paletteForColor(todayColor)
	tomorrowPal := paletteForColor(tomorrowColor)

	const (
		mainCX, mainCY, mainR   = 0.42, 0.42, 0.39
		badgeCX, badgeCY        = 0.72, 0.72
		ringR, badgeR           = 0.265, 0.205
		ringR2, badgeR2, mainR2 = ringR * ringR, badgeR * badgeR, mainR * mainR
		subSamples              = 4
		invSubTotal             = 1.0 / float64(subSamples*subSamples)
	)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var sumRA, sumGA, sumBA, sumA float64

			for sy := 0; sy < subSamples; sy++ {
				v := (float64(py) + (float64(sy)+0.5)/float64(subSamples)) / float64(size)
				for sx := 0; sx < subSamples; sx++ {
					u := (float64(px) + (float64(sx)+0.5)/float64(subSamples)) / float64(size)

					bdx := u - badgeCX
					bdy := v - badgeCY
					bDist2 := bdx*bdx + bdy*bdy

					var r, g, b, a float64
					switch {
					case bDist2 <= badgeR2:
						r, g, b = shadeSphere(tomorrowPal, bdx, bdy, badgeR)
						a = 1.0
					case bDist2 <= ringR2:
						// Anneau sombre opaque pour séparer nettement deux couleurs identiques.
						r, g, b = 24, 28, 36
						a = 1.0
					default:
						mdx := u - mainCX
						mdy := v - mainCY
						if mdx*mdx+mdy*mdy <= mainR2 {
							r, g, b = shadeSphere(todayPal, mdx, mdy, mainR)
							a = 1.0
						}
					}

					sumRA += r * a
					sumGA += g * a
					sumBA += b * a
					sumA += a
				}
			}

			if sumA <= 0 {
				continue
			}

			img.SetNRGBA(px, py, color.NRGBA{
				R: clampByte(sumRA / sumA),
				G: clampByte(sumGA / sumA),
				B: clampByte(sumBA / sumA),
				A: clampByte((sumA * invSubTotal) * 255.0),
			})
		}
	}

	return img
}

// shadeSphere calcule un léger dégradé sphérique pour donner du relief à la pastille.
func shadeSphere(pal tempoPalette, dx, dy, r float64) (float64, float64, float64) {
	nx := dx / r
	ny := dy / r
	nzSq := 1.0 - nx*nx - ny*ny
	if nzSq < 0 {
		nzSq = 0
	}
	nz := math.Sqrt(nzSq)

	// Direction lumineuse en haut à gauche, normalisée.
	const (
		lx = -0.3504556
		ly = -0.4505858
		lz = 0.8210674
	)
	dot := nx*lx + ny*ly + nz*lz
	if dot < 0 {
		dot = 0
	} else if dot > 1 {
		dot = 1
	}

	const mid = 0.75
	if dot >= mid {
		t := (dot - mid) / (1.0 - mid)
		return lerp3(pal.base, pal.highlight, t)
	}
	t := dot / mid
	return lerp3(pal.shadow, pal.base, t)
}

func lerp3(a, b [3]float64, t float64) (float64, float64, float64) {
	return a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// encodeICO encode plusieurs images NRGBA dans un fichier ICO Windows 32 bits (BGRA DIB).
func encodeICO(imgs []*image.NRGBA) []byte {
	if len(imgs) == 0 {
		return nil
	}

	count := len(imgs)
	headerSize := 6 + count*16

	dibPayloads := make([][]byte, count)
	offsets := make([]int, count)
	curOffset := headerSize

	for i, img := range imgs {
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		andRowBytes := ((w + 31) / 32) * 4
		xorSize := w * h * 4
		andSize := andRowBytes * h
		dibSize := 40 + xorSize + andSize

		dib := make([]byte, dibSize)
		binary.LittleEndian.PutUint32(dib[0:4], 40)
		binary.LittleEndian.PutUint32(dib[4:8], uint32(int32(w)))
		binary.LittleEndian.PutUint32(dib[8:12], uint32(int32(h*2)))
		binary.LittleEndian.PutUint16(dib[12:14], 1)
		binary.LittleEndian.PutUint16(dib[14:16], 32)
		binary.LittleEndian.PutUint32(dib[16:20], 0)
		binary.LittleEndian.PutUint32(dib[20:24], uint32(xorSize))

		xorOff := 40
		andOff := 40 + xorSize

		// Les lignes XOR et AND d'un DIB Windows sont stockées de bas en haut.
		for row := 0; row < h; row++ {
			srcY := b.Min.Y + (h - 1 - row)
			rowXor := xorOff + row*w*4
			rowAnd := andOff + row*andRowBytes

			for col := 0; col < w; col++ {
				c := img.NRGBAAt(b.Min.X+col, srcY)
				pxOff := rowXor + col*4
				dib[pxOff] = c.B
				dib[pxOff+1] = c.G
				dib[pxOff+2] = c.R
				dib[pxOff+3] = c.A

				if c.A == 0 {
					dib[rowAnd+col/8] |= 0x80 >> uint(col%8)
				}
			}
		}

		dibPayloads[i] = dib
		offsets[i] = curOffset
		curOffset += dibSize
	}

	out := make([]byte, curOffset)
	// ICONDIR
	binary.LittleEndian.PutUint16(out[0:2], 0)
	binary.LittleEndian.PutUint16(out[2:4], 1)
	binary.LittleEndian.PutUint16(out[4:6], uint16(count))

	// ICONDIRENTRY
	for i, img := range imgs {
		b := img.Bounds()
		w, h := b.Dx(), b.Dy()
		var wb, hb uint8
		if w < 256 {
			wb = uint8(w)
		}
		if h < 256 {
			hb = uint8(h)
		}

		entryOff := 6 + i*16
		out[entryOff] = wb
		out[entryOff+1] = hb
		out[entryOff+2] = 0
		out[entryOff+3] = 0
		binary.LittleEndian.PutUint16(out[entryOff+4:entryOff+6], 1)
		binary.LittleEndian.PutUint16(out[entryOff+6:entryOff+8], 32)
		binary.LittleEndian.PutUint32(out[entryOff+8:entryOff+12], uint32(len(dibPayloads[i])))
		binary.LittleEndian.PutUint32(out[entryOff+12:entryOff+16], uint32(offsets[i]))

		copy(out[offsets[i]:], dibPayloads[i])
	}

	return out
}
