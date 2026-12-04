// Command genicon generates the Agent Todo multi-resolution brand icons:
//   - assets/appicon.ico (16, 20, 24, 32, 48, 64, 256 px)
//   - assets/appicon.icns (macOS 16, 32, 64, 128, 256, 512 px)
//   - cmd/todo-desktop/rsrc_windows_amd64.syso (Win32 RT_GROUP_ICON ID=3 for Wails + Explorer + Taskbar)
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const wailsAppIconResourceID = 3

func main() {
	root, err := os.Getwd()
	if err != nil {
		fatalf("getwd: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		fatalf("run genicon from repository root containing go.mod: %v", err)
	}

	icoSizes := []int{16, 20, 24, 32, 48, 64, 256}
	icoImages := make([]*image.NRGBA, len(icoSizes))
	for i, sz := range icoSizes {
		icoImages[i] = renderBrandIcon(sz)
	}

	icoBytes, iconPayloads, err := encodeICO(icoImages)
	if err != nil {
		fatalf("encodeICO: %v", err)
	}

	assetsDir := filepath.Join(root, "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		fatalf("mkdir assets: %v", err)
	}
	icoPath := filepath.Join(assetsDir, "appicon.ico")
	if err := os.WriteFile(icoPath, icoBytes, 0o644); err != nil {
		fatalf("write %s: %v", icoPath, err)
	}

	icnsBytes, err := encodeICNS()
	if err != nil {
		fatalf("encodeICNS: %v", err)
	}
	icnsPath := filepath.Join(assetsDir, "appicon.icns")
	if err := os.WriteFile(icnsPath, icnsBytes, 0o644); err != nil {
		fatalf("write %s: %v", icnsPath, err)
	}

	sysoBytes, err := encodeWin64IconSyso(icoSizes, iconPayloads, wailsAppIconResourceID)
	if err != nil {
		fatalf("encodeWin64IconSyso: %v", err)
	}
	sysoPath := filepath.Join(root, "cmd", "todo-desktop", "rsrc_windows_amd64.syso")
	if err := os.WriteFile(sysoPath, sysoBytes, 0o644); err != nil {
		fatalf("write %s: %v", sysoPath, err)
	}

	fmt.Printf("Generated:\n  %s (%d bytes)\n  %s (%d bytes)\n  %s (%d bytes)\n",
		icoPath, len(icoBytes), icnsPath, len(icnsBytes), sysoPath, len(sysoBytes))
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "genicon: "+format+"\n", args...)
	os.Exit(1)
}

// renderBrandIcon renders the warm-amber Agent Todo sticky note icon at size x size
// using 4x4 supersampled analytical SDFs so small tray sizes (16/20/24 px) and
// large taskbar/Explorer sizes (48/64/256 px) are equally crisp.
func renderBrandIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	const ss = 4
	invSS := 1.0 / float64(ss)
	invTotal := 1.0 / float64(ss*ss)

	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			var rSum, gSum, bSum, aSum float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(px) + (float64(sx)+0.5)*invSS) / float64(size)
					v := (float64(py) + (float64(sy)+0.5)*invSS) / float64(size)
					r, g, b, a := sampleBrandPixel(u, v)
					// Accumulate premultiplied for accurate anti-aliased edges.
					rSum += r * a
					gSum += g * a
					bSum += b * a
					aSum += a
				}
			}
			a := aSum * invTotal
			if a <= 1e-4 {
				continue
			}
			r := clamp01((rSum * invTotal) / a)
			g := clamp01((gSum * invTotal) / a)
			b := clamp01((bSum * invTotal) / a)
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(r * 255)),
				G: uint8(math.Round(g * 255)),
				B: uint8(math.Round(b * 255)),
				A: uint8(math.Round(clamp01(a) * 255)),
			})
		}
	}
	return img
}

func sampleBrandPixel(u, v float64) (r, g, b, a float64) {
	// Outer rounded sticky-note body in normalized [0..1] coordinates.
	const margin = 0.06
	const radius = 0.19
	const foldCut = 1.56 // diagonal cut u + v > foldCut in bottom-right corner

	dBox := sdfRoundedRect(u-0.5, v-0.5, 0.5-margin, 0.5-margin, radius)
	dCut := (u + v - foldCut) / math.Sqrt2
	dNote := math.Max(dBox, dCut)

	// Soft subtle ground shadow beneath the note (visible on light & dark bars).
	dShadow := math.Max(
		sdfRoundedRect(u-0.5, v-0.525, 0.5-margin, 0.5-margin, radius),
		(u+v-0.025-foldCut)/math.Sqrt2,
	)
	if dNote > 0 {
		if dShadow < 0.045 {
			t := clamp01(1.0 - math.Max(0, dShadow)/0.045)
			return 0.08, 0.05, 0.02, 0.28 * t * t
		}
		return 0, 0, 0, 0
	}

	// Base warm-amber gradient (#ea8a15 -> #c2570a -> #9a3906)
	tGrad := clamp01((v-margin)/(1.0-2*margin)*0.82 + (u-margin)/(1.0-2*margin)*0.18)
	r = lerp(0.92, 0.62, tGrad)
	g = lerp(0.54, 0.24, tGrad)
	b = lerp(0.09, 0.03, tGrad)
	a = 1.0

	// Subtle top warm highlight bar (stationery tape / specular bevel)
	if v < margin+0.075 {
		hi := clamp01(1.0 - (v-margin)/0.075)
		r, g, b = blendOver(r, g, b, 1.0, 0.92, 0.72, 0.24*hi)
	}

	// Crisp inner subtle dark border for sharp silhouette against bright backgrounds
	if dNote > -0.028 {
		r, g, b = blendOver(r, g, b, 0.45, 0.16, 0.02, 0.35)
	}

	// Bottom-right folded corner flap (light cream-gold triangle)
	foldX := 0.66
	foldY := 0.66
	if u >= foldX && v >= foldY && (u+v) <= foldCut {
		// Soft crease shadow just outside the flap
		r, g, b = 0.99, 0.90, 0.58
		// Subtle shading toward the diagonal crease
		distToDiag := clamp01((foldCut - (u + v)) / 0.22)
		r = lerp(0.95, 1.0, distToDiag)
		g = lerp(0.79, 0.94, distToDiag)
		b = lerp(0.38, 0.70, distToDiag)
		return r, g, b, 1.0
	}
	// Slight crease shadow along the left/top edge of the folded flap
	if u >= foldX-0.045 && u <= foldX && v >= foldY-0.02 && (u+v) <= foldCut {
		sh := clamp01(1.0 - (foldX-u)/0.045)
		r, g, b = blendOver(r, g, b, 0.32, 0.10, 0.01, 0.28*sh)
	}
	if v >= foldY-0.045 && v <= foldY && u >= foldX-0.02 && (u+v) <= foldCut {
		sh := clamp01(1.0 - (foldY-v)/0.045)
		r, g, b = blendOver(r, g, b, 0.32, 0.10, 0.01, 0.28*sh)
	}

	// Bold cream checklist emblem inside the note:
	// Row 1: bold checkmark on left + top bar
	// Row 2: second checklist bar
	// Row 3: shorter bottom bar (stops cleanly before the folded corner)
	dCheck1 := sdfSegment(u, v, 0.22, 0.33, 0.29, 0.40) - 0.042
	dCheck2 := sdfSegment(u, v, 0.29, 0.40, 0.43, 0.25) - 0.042
	dCheck := math.Min(dCheck1, dCheck2)

	dLine1 := sdfCapsule(u, v, 0.51, 0.33, 0.76, 0.33, 0.044)
	dLine2 := sdfCapsule(u, v, 0.25, 0.55, 0.75, 0.55, 0.044)
	dLine3 := sdfCapsule(u, v, 0.25, 0.74, 0.55, 0.74, 0.044)

	dGlyph := math.Min(math.Min(dCheck, dLine1), math.Min(dLine2, dLine3))
	if dGlyph <= 0 {
		if dCheck <= 0 {
			// Bright crisp cream-white checkmark
			return 1.0, 0.99, 0.95, 1.0
		}
		if dLine1 <= 0 || dLine2 <= 0 {
			return 1.0, 0.98, 0.92, 1.0
		}
		// Subtle warmer cream for third line
		return 0.99, 0.94, 0.80, 1.0
	}

	return r, g, b, a
}

func sdfRoundedRect(x, y, hx, hy, r float64) float64 {
	qx := math.Abs(x) - (hx - r)
	qy := math.Abs(y) - (hy - r)
	outside := math.Hypot(math.Max(qx, 0), math.Max(qy, 0))
	inside := math.Min(math.Max(qx, qy), 0)
	return outside + inside - r
}

func sdfSegment(px, py, ax, ay, bx, by float64) float64 {
	pax, pay := px-ax, py-ay
	bax, bay := bx-ax, by-ay
	den := bax*bax + bay*bay
	if den <= 1e-12 {
		return math.Hypot(pax, pay)
	}
	h := clamp01((pax*bax + pay*bay) / den)
	return math.Hypot(pax-bax*h, pay-bay*h)
}

func sdfCapsule(px, py, ax, ay, bx, by, r float64) float64 {
	return sdfSegment(px, py, ax, ay, bx, by) - r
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

func lerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func blendOver(br, bg, bb, fr, fg, fb, fa float64) (float64, float64, float64) {
	return br*(1-fa) + fr*fa, bg*(1-fa) + fg*fa, bb*(1-fa) + fb*fa
}

// encodeICO encodes images into a multi-size Windows .ico container.
// Sizes <= 64 are written as 32-bit BGRA BMP DIBs (with explicit AND mask)
// for maximum Win32 API compatibility; 256 px is written as PNG.
func encodeICO(images []*image.NRGBA) ([]byte, [][]byte, error) {
	payloads := make([][]byte, len(images))
	for i, img := range images {
		sz := img.Bounds().Dx()
		if sz >= 256 {
			var pb bytes.Buffer
			if err := png.Encode(&pb, img); err != nil {
				return nil, nil, err
			}
			payloads[i] = pb.Bytes()
		} else {
			payloads[i] = encodeIconDIB(img)
		}
	}

	var buf bytes.Buffer
	// ICONDIR (6 bytes)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))           // idReserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))           // idType = ICO
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(images))) // idCount

	offset := uint32(6 + 16*len(images))
	for i, img := range images {
		sz := img.Bounds().Dx()
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)                                                    // bWidth
		buf.WriteByte(dim)                                                    // bHeight
		buf.WriteByte(0)                                                      // bColorCount
		buf.WriteByte(0)                                                      // bReserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))                // wPlanes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))               // wBitCount
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(payloads[i]))) // dwBytesInRes
		_ = binary.Write(&buf, binary.LittleEndian, offset)                   // dwImageOffset
		offset += uint32(len(payloads[i]))
	}
	for _, p := range payloads {
		buf.Write(p)
	}
	return buf.Bytes(), payloads, nil
}

// encodeIconDIB writes a 40-byte BITMAPINFOHEADER + bottom-up 32bpp BGRA pixels
// + DWORD-aligned monochrome AND mask (standard Win32 ICO/RT_ICON DIB payload).
func encodeIconDIB(img *image.NRGBA) []byte {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	maskRowBytes := ((w + 31) / 32) * 4
	xorBytes := w * h * 4
	andBytes := maskRowBytes * h

	var buf bytes.Buffer
	buf.Grow(40 + xorBytes + andBytes)

	_ = binary.Write(&buf, binary.LittleEndian, uint32(40))                // biSize
	_ = binary.Write(&buf, binary.LittleEndian, int32(w))                  // biWidth
	_ = binary.Write(&buf, binary.LittleEndian, int32(h*2))                // biHeight (XOR + AND)
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))                 // biPlanes
	_ = binary.Write(&buf, binary.LittleEndian, uint16(32))                // biBitCount
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biCompression (BI_RGB)
	_ = binary.Write(&buf, binary.LittleEndian, uint32(xorBytes+andBytes)) // biSizeImage
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biXPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, int32(0))                  // biYPelsPerMeter
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrUsed
	_ = binary.Write(&buf, binary.LittleEndian, uint32(0))                 // biClrImportant

	// Bottom-up BGRA pixels
	for y := h - 1; y >= 0; y-- {
		for x := 0; x < w; x++ {
			c := img.NRGBAAt(x, y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// Bottom-up 1bpp AND mask (1 = transparent where alpha == 0, 0 = opaque/blended)
	maskRow := make([]byte, maskRowBytes)
	for y := h - 1; y >= 0; y-- {
		clear(maskRow)
		for x := 0; x < w; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				maskRow[x/8] |= 1 << uint(7-(x%8))
			}
		}
		buf.Write(maskRow)
	}
	return buf.Bytes()
}

// encodeICNS builds a macOS .icns bundle containing modern PNG-backed icon types.
func encodeICNS() ([]byte, error) {
	entries := []struct {
		tag  string
		size int
	}{
		{"icp4", 16},
		{"icp5", 32},
		{"icp6", 64},
		{"ic07", 128},
		{"ic08", 256},
		{"ic09", 512},
	}

	var body bytes.Buffer
	for _, e := range entries {
		img := renderBrandIcon(e.size)
		var pb bytes.Buffer
		if err := png.Encode(&pb, img); err != nil {
			return nil, err
		}
		chunkLen := uint32(8 + pb.Len())
		body.WriteString(e.tag)
		_ = binary.Write(&body, binary.BigEndian, chunkLen)
		body.Write(pb.Bytes())
	}

	var out bytes.Buffer
	out.WriteString("icns")
	_ = binary.Write(&out, binary.BigEndian, uint32(8+body.Len()))
	out.Write(body.Bytes())
	return out.Bytes(), nil
}

// encodeWin64IconSyso emits a minimal, standards-compliant Windows x64 COFF .syso
// containing a single .rsrc section with RT_ICON (3) images and RT_GROUP_ICON (14)
// at groupID (3 = Wails winc.AppIconID). Go's linker embeds this automatically into
// windows/amd64 binaries so Explorer, Taskbar, Start Menu, and Wails all load it.
func encodeWin64IconSyso(sizes []int, payloads [][]byte, groupID uint16) ([]byte, error) {
	if len(sizes) != len(payloads) || len(sizes) == 0 {
		return nil, fmt.Errorf("mismatched icon sizes/payloads")
	}

	// Build RT_GROUP_ICON payload (GRPICONDIR + N * GRPICONDIRENTRY).
	var grp bytes.Buffer
	_ = binary.Write(&grp, binary.LittleEndian, uint16(0))          // idReserved
	_ = binary.Write(&grp, binary.LittleEndian, uint16(1))          // idType = ICO
	_ = binary.Write(&grp, binary.LittleEndian, uint16(len(sizes))) // idCount
	for i, sz := range sizes {
		dim := byte(sz)
		if sz >= 256 {
			dim = 0
		}
		grp.WriteByte(dim)                                                    // bWidth
		grp.WriteByte(dim)                                                    // bHeight
		grp.WriteByte(0)                                                      // bColorCount
		grp.WriteByte(0)                                                      // bReserved
		_ = binary.Write(&grp, binary.LittleEndian, uint16(1))                // wPlanes
		_ = binary.Write(&grp, binary.LittleEndian, uint16(32))               // wBitCount
		_ = binary.Write(&grp, binary.LittleEndian, uint32(len(payloads[i]))) // dwBytesInRes
		_ = binary.Write(&grp, binary.LittleEndian, uint16(i+1))              // nID (1..N)
	}
	groupPayload := grp.Bytes()

	// Layout inside .rsrc section:
	//   DirRoot (Types: 3=RT_ICON, 14=RT_GROUP_ICON)
	//   DirIcons (IDs: 1..N)
	//   DirGroups (ID: groupID)
	//   DirIconLangs[0..N-1] (Lang: 0x0409)
	//   DirGroupLang (Lang: 0x0409)
	//   DataEntries[0..N-1] (for icons)
	//   DataEntryGroup (for group)
	//   Raw data blobs (4-byte aligned)
	n := len(sizes)
	dirSize := func(entries int) uint32 { return uint32(16 + entries*8) }

	offRoot := uint32(0)
	offIconsDir := offRoot + dirSize(2)
	offGroupsDir := offIconsDir + dirSize(n)
	offIconLangs := offGroupsDir + dirSize(1)
	offGroupLang := offIconLangs + uint32(n)*dirSize(1)
	offDataEntries := offGroupLang + dirSize(1)
	offBlobs := offDataEntries + uint32(n+1)*16

	align4 := func(v uint32) uint32 { return (v + 3) &^ 3 }
	offBlobs = align4(offBlobs)

	blobOffsets := make([]uint32, n+1)
	cur := offBlobs
	for i := 0; i < n; i++ {
		blobOffsets[i] = cur
		cur = align4(cur + uint32(len(payloads[i])))
	}
	blobOffsets[n] = cur
	rsrcTotalSize := align4(cur + uint32(len(groupPayload)))

	rsrc := make([]byte, rsrcTotalSize)
	putDirHeader := func(off uint32, idEntries uint16) {
		binary.LittleEndian.PutUint16(rsrc[off+12:], 0)         // NumberOfNamedEntries
		binary.LittleEndian.PutUint16(rsrc[off+14:], idEntries) // NumberOfIdEntries
	}
	putDirEntry := func(off uint32, id uint32, target uint32, isSubdir bool) {
		binary.LittleEndian.PutUint32(rsrc[off:], id)
		if isSubdir {
			target |= 0x80000000
		}
		binary.LittleEndian.PutUint32(rsrc[off+4:], target)
	}

	// Root directory: Type 3 (RT_ICON) and Type 14 (RT_GROUP_ICON)
	putDirHeader(offRoot, 2)
	putDirEntry(offRoot+16, 3, offIconsDir, true)
	putDirEntry(offRoot+24, 14, offGroupsDir, true)

	// Level 2: RT_ICON IDs 1..N
	putDirHeader(offIconsDir, uint16(n))
	for i := 0; i < n; i++ {
		langDirOff := offIconLangs + uint32(i)*dirSize(1)
		putDirEntry(offIconsDir+16+uint32(i)*8, uint32(i+1), langDirOff, true)
		putDirHeader(langDirOff, 1)
		dataEntryOff := offDataEntries + uint32(i)*16
		putDirEntry(langDirOff+16, 0x0409, dataEntryOff, false)
	}

	// Level 2: RT_GROUP_ICON ID = groupID
	putDirHeader(offGroupsDir, 1)
	putDirEntry(offGroupsDir+16, uint32(groupID), offGroupLang, true)
	putDirHeader(offGroupLang, 1)
	groupDataEntryOff := offDataEntries + uint32(n)*16
	putDirEntry(offGroupLang+16, 0x0409, groupDataEntryOff, false)

	// Data entries + relocations (IMAGE_REL_AMD64_ADDR32NB = 0x0003)
	type coffReloc struct {
		VirtualAddress   uint32
		SymbolTableIndex uint32
		Type             uint16
	}
	relocs := make([]coffReloc, 0, n+1)

	for i := 0; i < n; i++ {
		deOff := offDataEntries + uint32(i)*16
		binary.LittleEndian.PutUint32(rsrc[deOff+0:], blobOffsets[i])
		binary.LittleEndian.PutUint32(rsrc[deOff+4:], uint32(len(payloads[i])))
		copy(rsrc[blobOffsets[i]:], payloads[i])
		relocs = append(relocs, coffReloc{
			VirtualAddress:   deOff,
			SymbolTableIndex: 0,
			Type:             0x0003, // IMAGE_REL_AMD64_ADDR32NB
		})
	}
	binary.LittleEndian.PutUint32(rsrc[groupDataEntryOff+0:], blobOffsets[n])
	binary.LittleEndian.PutUint32(rsrc[groupDataEntryOff+4:], uint32(len(groupPayload)))
	copy(rsrc[blobOffsets[n]:], groupPayload)
	relocs = append(relocs, coffReloc{
		VirtualAddress:   groupDataEntryOff,
		SymbolTableIndex: 0,
		Type:             0x0003,
	})

	// Assemble COFF object file:
	//   20-byte COFF Header
	//   40-byte .rsrc Section Header
	//   rsrc bytes
	//   relocations (10 bytes each)
	//   1 symbol (18 bytes)
	//   4-byte string table length (=4)
	const ptrRawData = uint32(20 + 40)
	ptrRelocs := ptrRawData + uint32(len(rsrc))
	ptrSymTab := ptrRelocs + uint32(len(relocs)*10)

	var out bytes.Buffer
	// IMAGE_FILE_HEADER (20 bytes)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0x8664)) // Machine = AMD64
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))      // NumberOfSections
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))      // TimeDateStamp
	_ = binary.Write(&out, binary.LittleEndian, ptrSymTab)      // PointerToSymbolTable
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))      // NumberOfSymbols
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))      // SizeOfOptionalHeader
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))      // Characteristics

	// IMAGE_SECTION_HEADER ".rsrc" (40 bytes)
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))           // VirtualSize
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))           // VirtualAddress
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrc)))   // SizeOfRawData
	_ = binary.Write(&out, binary.LittleEndian, ptrRawData)          // PointerToRawData
	_ = binary.Write(&out, binary.LittleEndian, ptrRelocs)           // PointerToRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))           // PointerToLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocs))) // NumberOfRelocations
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))           // NumberOfLinenumbers
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x40000040))  // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ

	// Section raw bytes
	out.Write(rsrc)

	// Relocations
	for _, rel := range relocs {
		_ = binary.Write(&out, binary.LittleEndian, rel.VirtualAddress)
		_ = binary.Write(&out, binary.LittleEndian, rel.SymbolTableIndex)
		_ = binary.Write(&out, binary.LittleEndian, rel.Type)
	}

	// Symbol 0: ".rsrc" section symbol (18 bytes)
	out.Write([]byte{'.', 'r', 's', 'r', 'c', 0, 0, 0})
	_ = binary.Write(&out, binary.LittleEndian, uint32(0)) // Value
	_ = binary.Write(&out, binary.LittleEndian, int16(1))  // SectionNumber (1-based)
	_ = binary.Write(&out, binary.LittleEndian, uint16(0)) // Type
	out.WriteByte(3)                                       // StorageClass = IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)                                       // NumberOfAuxSymbols

	// Empty COFF string table (4-byte size field = 4)
	_ = binary.Write(&out, binary.LittleEndian, uint32(4))

	return out.Bytes(), nil
}
