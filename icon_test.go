package main

import (
	"bytes"
	"encoding/binary"
	"image/png"
	"strings"
	"testing"
)

func TestGenerateICO(t *testing.T) {
	combos := [][2]string{
		{"BLEU", "ROUGE"},
		{"BLEU", "BLEU"},
		{"BLANC", "BLANC"},
		{"ROUGE", "INCONNU"},
		{"ERREUR", "ERREUR"},
	}

	expectedSizes := []int{16, 20, 24, 32, 48, 64}
	expectedTotalLen := 6 + len(expectedSizes)*16
	for _, sz := range expectedSizes {
		andRowBytes := ((sz + 31) / 32) * 4
		expectedTotalLen += 40 + sz*sz*4 + andRowBytes*sz
	}

	for _, c := range combos {
		ico := generateSystrayIconForOS("windows", c[0], c[1])
		if len(ico) != expectedTotalLen {
			t.Fatalf("ICO (%s, %s): taille=%d, attendu=%d", c[0], c[1], len(ico), expectedTotalLen)
		}

		reserved := binary.LittleEndian.Uint16(ico[0:2])
		icoType := binary.LittleEndian.Uint16(ico[2:4])
		count := binary.LittleEndian.Uint16(ico[4:6])
		if reserved != 0 || icoType != 1 || int(count) != len(expectedSizes) {
			t.Fatalf("ICO (%s, %s): header invalide reserved=%d type=%d count=%d", c[0], c[1], reserved, icoType, count)
		}

		for i, sz := range expectedSizes {
			entryOff := 6 + i*16
			w := int(ico[entryOff])
			h := int(ico[entryOff+1])
			planes := binary.LittleEndian.Uint16(ico[entryOff+4 : entryOff+6])
			bpp := binary.LittleEndian.Uint16(ico[entryOff+6 : entryOff+8])
			bytesInRes := binary.LittleEndian.Uint32(ico[entryOff+8 : entryOff+12])
			imgOffset := binary.LittleEndian.Uint32(ico[entryOff+12 : entryOff+16])

			if w != sz || h != sz || planes != 1 || bpp != 32 {
				t.Fatalf("ICO (%s, %s) entrée %d: w=%d h=%d planes=%d bpp=%d", c[0], c[1], i, w, h, planes, bpp)
			}
			if int(imgOffset)+int(bytesInRes) > len(ico) {
				t.Fatalf("ICO (%s, %s) entrée %d: dépassement offset=%d size=%d total=%d", c[0], c[1], i, imgOffset, bytesInRes, len(ico))
			}

			dib := ico[imgOffset : imgOffset+bytesInRes]
			biSize := binary.LittleEndian.Uint32(dib[0:4])
			biWidth := int32(binary.LittleEndian.Uint32(dib[4:8]))
			biHeight := int32(binary.LittleEndian.Uint32(dib[8:12]))
			biBitCount := binary.LittleEndian.Uint16(dib[14:16])
			biCompression := binary.LittleEndian.Uint32(dib[16:20])
			biSizeImage := binary.LittleEndian.Uint32(dib[20:24])

			if biSize != 40 || biWidth != int32(sz) || biHeight != int32(sz*2) || biBitCount != 32 || biCompression != 0 || biSizeImage != uint32(sz*sz*4) {
				t.Fatalf("ICO (%s, %s) DIB %d invalide: size=%d w=%d h=%d bpp=%d comp=%d imgSize=%d",
					c[0], c[1], i, biSize, biWidth, biHeight, biBitCount, biCompression, biSizeImage)
			}
		}
	}
}

func TestGeneratePNG(t *testing.T) {
	raw := generateSystrayIconForOS("darwin", "BLEU", "ROUGE")
	if len(raw) == 0 {
		t.Fatal("PNG vide")
	}

	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("erreur décodage PNG: %v", err)
	}
	if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
		t.Fatalf("dimensions PNG=%dx%d, attendu 96x96", img.Bounds().Dx(), img.Bounds().Dy())
	}
}

func TestTodayTomorrowDistinctPixels(t *testing.T) {
	img := renderTempoIcon(64, "BLEU", "ROUGE")

	mainPx := img.NRGBAAt(22, 22)
	if mainPx.A != 255 || int(mainPx.B) <= int(mainPx.R)+80 {
		t.Fatalf("pixel principal (22,22) attendu bleu opaque, obtenu %+v", mainPx)
	}

	badgePx := img.NRGBAAt(46, 46)
	if badgePx.A != 255 || int(badgePx.R) <= int(badgePx.B)+80 {
		t.Fatalf("pixel badge (46,46) attendu rouge opaque, obtenu %+v", badgePx)
	}

	ringPx := img.NRGBAAt(35, 35)
	if ringPx.A != 255 || ringPx.R >= 60 || ringPx.G >= 60 || ringPx.B >= 60 {
		t.Fatalf("pixel anneau (35,35) attendu sombre opaque, obtenu %+v", ringPx)
	}

	cornerPx := img.NRGBAAt(0, 0)
	if cornerPx.A != 0 {
		t.Fatalf("pixel coin (0,0) attendu transparent, obtenu %+v", cornerPx)
	}
}

func TestUnknownDistinctFromWhite(t *testing.T) {
	img := renderTempoIcon(64, "BLANC", "INCONNU")

	whitePx := img.NRGBAAt(22, 22)
	if whitePx.A != 255 || whitePx.R <= 220 || whitePx.G <= 220 || whitePx.B <= 220 {
		t.Fatalf("pixel BLANC (22,22) attendu blanc lumineux, obtenu %+v", whitePx)
	}

	unknownPx := img.NRGBAAt(46, 46)
	if unknownPx.A != 255 || unknownPx.R >= 170 || unknownPx.G >= 170 || unknownPx.B >= 170 {
		t.Fatalf("pixel INCONNU (46,46) attendu gris plus sombre, obtenu %+v", unknownPx)
	}
}

func TestFormatTooltip(t *testing.T) {
	snap := Data{
		CurrentTarif:  0.756,
		TodayColor:    "INCONNU",
		TomorrowColor: "INCONNU",
		Horaire:       "Heures Pleines",
	}

	tip := formatTooltip(snap)
	if !strings.Contains(tip, "INCONNU") || !strings.Contains(tip, "Aujourd'hui") || !strings.Contains(tip, "Demain") {
		t.Fatalf("tooltip incomplet: %q", tip)
	}
	if runeLen := len([]rune(tip)); runeLen > 127 {
		t.Fatalf("tooltip trop long pour Windows (%d runes > 127): %q", runeLen, tip)
	}

	snap2 := Data{
		CurrentTarif:  0.165,
		TodayColor:    "BLEU",
		TomorrowColor: "ROUGE",
		Horaire:       "Heures Creuses",
	}
	tip2 := formatTooltip(snap2)
	if !strings.Contains(tip2, "BLEU") || !strings.Contains(tip2, "ROUGE") {
		t.Fatalf("tooltip ne contient pas les deux couleurs: %q", tip2)
	}
}
