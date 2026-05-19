package hgl

import (
	"encoding/json"
	"fmt"
	"hash/crc32"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"unicode/utf16"

	"github.com/ricochhet/hgl/pkg/rw"
)

const (
	endToken        uint32 = 1147496776
	encPatternFlag         = rw.I32
	encPatternLen          = rw.I32
	encPatternTermi        = rw.I32
	encFileNameLen         = rw.I32
	encUsedInX86           = rw.I32
	encUsedInX64           = rw.I32
	encLocalization        = rw.U16
	encFileSize            = rw.I64
	encDatOffset           = rw.I64
	encHash                = rw.U32
	encMore                = rw.I32
	encHeaderFields        = 15 * rw.U32
)

type Patches struct {
	Patches []Patch `json:"patches"`
}

type Patch struct {
	Idx string `json:"idx"`
	Dat string `json:"dat"`
}

type Index struct {
	Header   Header    `json:"header"`
	Patterns []Pattern `json:"searchPatterns"`
	Files    []Entry   `json:"files"`
}

type Header struct {
	PatchType            uint32 `json:"patchType"`
	PatchMajorVersion    uint32 `json:"patchMajor"`
	PatchMinorVersion    uint32 `json:"patchMinor"`
	PatchBuildVersion    uint32 `json:"patchBuild"`
	PatchPrivateVersion  uint32 `json:"patchPrivate"`
	RequiredMajorVersion uint32 `json:"requiredMajor"`
	RequiredMinorVersion uint32 `json:"requiredMinor"`
	RequiredBuildVersion uint32 `json:"requiredBuild"`
	RequiredPrivate      uint32 `json:"requiredPrivate"`
	Unknown1             uint32 `json:"unknown1"`
	Unknown2             uint32 `json:"unknown2"`
	Unknown3             uint32 `json:"unknown3"`
	Unknown4             uint32 `json:"unknown4"`
	Unknown5             uint32 `json:"unknown5"`
	EndToken             uint32 `json:"endToken"`
}

type Pattern struct {
	Value string `json:"pattern"`
}

type Entry struct {
	FileName     string `json:"fileName"`
	UsedInX86    bool   `json:"usedInX86"`
	UsedInX64    bool   `json:"usedInX64"`
	Localization int16  `json:"localization"`
	FileSize     int64  `json:"fileSize"`
	DatOffset    int64  `json:"datOffset"`
	Hash         uint32 `json:"hash"`
}

type Archive struct {
	Index *Index
	Files map[string][]byte
}

type LocaleRegistry struct {
	m map[string]int16
}

type Filter struct {
	locales map[int16]struct{}
	archs   []string
}

type CRC32Match struct {
	Want uint32
	Got  uint32
}

func PackWithIndex(dir, idxOut, datOut string) error {
	files := make(map[string][]byte)

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		files[filepath.ToSlash(rel)] = data

		return nil
	})
	if err != nil {
		return err
	}

	idxBytes, datBytes, err := Build(files, DefaultLocaleRegistry(), nil).Pack()
	if err != nil {
		return err
	}

	if err := os.WriteFile(idxOut, idxBytes, 0o644); err != nil {
		return err
	}

	if err := os.WriteFile(datOut, datBytes, 0o644); err != nil {
		return err
	}

	return nil
}

func Unpack(manifest, output string) error {
	data, err := os.ReadFile(manifest)
	if err != nil {
		return err
	}

	var p Patches
	if err := json.Unmarshal(data, &p); err != nil {
		return err
	}

	for _, patch := range p.Patches {
		log.Printf("Unpacking: %s + %s\n", patch.Idx, patch.Dat)

		idxBytes, err := os.ReadFile(patch.Idx)
		if err != nil {
			return err
		}

		datBytes, err := os.ReadFile(patch.Dat)
		if err != nil {
			return err
		}

		a, err := Open(idxBytes, datBytes, nil)
		if err != nil {
			return err
		}

		if err := a.Extract(output); err != nil {
			return err
		}
	}

	return nil
}

func Decode(buf []byte) (*Index, error) {
	r := rw.NewReader(buf)

	version := r.U32()
	if version > 4 {
		return nil, fmt.Errorf("not a patch index file (version=%d)", version)
	}

	idx := &Index{}
	idx.Header.PatchType = version
	idx.Header.PatchMajorVersion = r.U32()
	idx.Header.PatchMinorVersion = r.U32()
	idx.Header.PatchBuildVersion = r.U32()
	idx.Header.PatchPrivateVersion = r.U32()
	idx.Header.RequiredMajorVersion = r.U32()
	idx.Header.RequiredMinorVersion = r.U32()
	idx.Header.RequiredBuildVersion = r.U32()
	idx.Header.RequiredPrivate = r.U32()
	idx.Header.Unknown1 = r.U32()
	idx.Header.Unknown2 = r.U32()
	idx.Header.Unknown3 = r.U32()
	idx.Header.Unknown4 = r.U32()
	idx.Header.Unknown5 = r.U32()
	idx.Header.EndToken = r.U32()

	if idx.Header.EndToken != endToken {
		return nil, fmt.Errorf("invalid end token in header: %d", idx.Header.EndToken)
	}

	for r.I32() != 0 {
		charCount := r.I32()
		idx.Patterns = append(idx.Patterns, Pattern{Value: r.UTF16(int(charCount))})
	}

	for {
		charCount := r.I32()
		entry := Entry{
			FileName:     r.UTF16(int(charCount)),
			UsedInX86:    r.I32() != 0,
			UsedInX64:    r.I32() != 0,
			Localization: int16(r.U16()),
			FileSize:     r.I64(),
			DatOffset:    r.I64(),
			Hash:         r.U32(),
		}
		more := r.I32()

		idx.Files = append(idx.Files, entry)

		if more == -1 {
			break
		}
	}

	return idx, nil
}

func Encode(idx *Index) ([]byte, error) {
	size := encodedSize(idx)
	w := rw.NewWriter(make([]byte, size))

	w.U32(idx.Header.PatchType)
	w.U32(idx.Header.PatchMajorVersion)
	w.U32(idx.Header.PatchMinorVersion)
	w.U32(idx.Header.PatchBuildVersion)
	w.U32(idx.Header.PatchPrivateVersion)
	w.U32(idx.Header.RequiredMajorVersion)
	w.U32(idx.Header.RequiredMinorVersion)
	w.U32(idx.Header.RequiredBuildVersion)
	w.U32(idx.Header.RequiredPrivate)
	w.U32(idx.Header.Unknown1)
	w.U32(idx.Header.Unknown2)
	w.U32(idx.Header.Unknown3)
	w.U32(idx.Header.Unknown4)
	w.U32(idx.Header.Unknown5)
	w.U32(idx.Header.EndToken)

	for _, p := range idx.Patterns {
		w.I32(1)
		w.I32(int32(utf16Len(p.Value)))
		w.UTF16(p.Value)
	}

	w.I32(0)

	for i, f := range idx.Files {
		w.I32(int32(utf16Len(f.FileName)))
		w.UTF16(f.FileName)
		w.BoolI32(f.UsedInX86)
		w.BoolI32(f.UsedInX64)
		w.U16(uint16(f.Localization))
		w.I64(f.FileSize)
		w.I64(f.DatOffset)
		w.U32(f.Hash)

		if i == len(idx.Files)-1 {
			w.I32(-1)
		} else {
			w.I32(0)
		}
	}

	if w.Pos() != size {
		return nil, fmt.Errorf(
			"encode size mismatch: wrote %d, expected %d",
			w.Pos(),
			size,
		)
	}

	return w.Bytes(), nil
}

func ReadIndex(path string) (*Index, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return Decode(data)
}

func WriteIndex(idx *Index, path string) error {
	data, err := Encode(idx)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

func ReadIndexJSON(path string) (*Index, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	return IndexFromJSON(data)
}

func WriteIndexJSON(idx *Index, path string) error {
	data, err := IndexToJSON(idx)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}

	return os.WriteFile(path, data, 0o644)
}

func IndexToJSON(idx *Index) ([]byte, error) {
	data, err := json.MarshalIndent(idx, "", "  ")
	if err != nil {
		return nil, err
	}

	return data, nil
}

func IndexFromJSON(data []byte) (*Index, error) {
	var idx Index
	if err := json.Unmarshal(data, &idx); err != nil {
		return nil, err
	}

	return &idx, nil
}

func (a *Archive) Get(name string) ([]byte, bool) {
	return a.GetLocalized(name, 0)
}

func (a *Archive) GetLocalized(name string, loc int16) ([]byte, bool) {
	v, ok := a.Files[key(name, loc)]
	return v, ok
}

func (a *Archive) Set(name string, data []byte) bool {
	return a.SetLocalized(name, 0, data)
}

func (a *Archive) SetLocalized(name string, loc int16, data []byte) bool {
	key := key(name, loc)
	if _, ok := a.Files[key]; !ok {
		return false
	}

	a.Files[key] = data

	return true
}

func (a *Archive) Has(name string) bool {
	_, ok := a.Files[key(name, 0)]
	return ok
}

func (a *Archive) HasLocalized(name string, loc int16) bool {
	_, ok := a.Files[key(name, loc)]
	return ok
}

func Open(idxBytes, datBytes []byte, f *Filter) (*Archive, error) {
	idx, err := Decode(idxBytes)
	if err != nil {
		return nil, err
	}

	a := &Archive{
		Index: idx,
		Files: make(map[string][]byte, len(idx.Files)),
	}

	for _, e := range idx.Files {
		if e.FileSize <= 0 || !f.allows(&e) {
			continue
		}

		end := e.DatOffset + e.FileSize
		if end > int64(len(datBytes)) {
			return nil, fmt.Errorf(
				"entry %q exceeds dat bounds (offset=%d size=%d datLen=%d)",
				e.FileName,
				e.DatOffset,
				e.FileSize,
				len(datBytes),
			)
		}

		buf := make([]byte, e.FileSize)
		copy(buf, datBytes[e.DatOffset:end])
		a.Files[key(e.FileName, e.Localization)] = buf
	}

	return a, nil
}

func (a *Archive) Pack() (idxBytes, datBytes []byte, err error) {
	var (
		size   int64
		offset int64
	)

	for _, e := range a.Index.Files {
		key := key(e.FileName, e.Localization)
		if data, ok := a.Files[key]; ok {
			size += int64(len(data))
		} else {
			size += e.FileSize
		}
	}

	dat := make([]byte, size)

	for i := range a.Index.Files {
		e := &a.Index.Files[i]
		key := key(e.FileName, e.Localization)

		e.DatOffset = offset

		if data, ok := a.Files[key]; ok {
			e.FileSize = int64(len(data))
			e.Hash = crc32.ChecksumIEEE(data)
			copy(dat[offset:], data)
		}

		offset += e.FileSize
	}

	idxBytes, err = Encode(a.Index)
	if err != nil {
		return nil, nil, err
	}

	return idxBytes, dat, nil
}

func (a *Archive) Extract(path string) error {
	if err := os.MkdirAll(path, 0o755); err != nil {
		return err
	}

	for _, e := range a.Index.Files {
		key := key(e.FileName, e.Localization)

		data, ok := a.Files[key]
		if !ok {
			continue
		}

		target := filepath.Join(path, filepath.FromSlash(e.FileName))
		if e.Localization != 0 {
			target += fmt.Sprintf(".%d", e.Localization)
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}

		if err := os.WriteFile(target, data, 0o644); err != nil {
			return err
		}
	}

	return nil
}

func Build(files map[string][]byte, lr *LocaleRegistry, f *Filter) *Archive {
	var offset int64

	idx := defaultIndex()
	a := &Archive{
		Index: idx,
		Files: make(map[string][]byte, len(files)),
	}

	keys := make([]string, 0, len(files))
	for f := range files {
		keys = append(keys, f)
	}

	sort.Strings(keys)

	for _, k := range keys {
		data := files[k]
		name, loc := lr.parseLocale(filepath.ToSlash(k))

		if !f.allowsLocale(loc) {
			continue
		}

		buf := make([]byte, len(data))
		copy(buf, data)

		entry := Entry{
			FileName:     name,
			UsedInX86:    true,
			UsedInX64:    true,
			Localization: loc,
			FileSize:     int64(len(buf)),
			DatOffset:    offset,
			Hash:         crc32.ChecksumIEEE(buf),
		}

		idx.Files = append(idx.Files, entry)
		a.Files[key(name, loc)] = buf
		offset += int64(len(buf))
	}

	return a
}

func BuildFromDir(dir string, lr *LocaleRegistry, f *Filter) (*Archive, error) {
	files := make(map[string][]byte)

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		files[filepath.ToSlash(rel)] = data

		return nil
	})
	if err != nil {
		return nil, err
	}

	return Build(files, lr, f), nil
}

func (a *Archive) ValidateCRC32() map[string]CRC32Match {
	m := make(map[string]CRC32Match)

	for _, e := range a.Index.Files {
		key := key(e.FileName, e.Localization)

		data, ok := a.Files[key]
		if !ok {
			continue
		}

		hash := crc32.ChecksumIEEE(data)
		if hash != e.Hash {
			m[key] = CRC32Match{Want: e.Hash, Got: hash}
		}
	}

	return m
}

func (a *Archive) LoadFromDir(dir string) {
	if a.Files == nil {
		a.Files = make(map[string][]byte)
	}

	for _, e := range a.Index.Files {
		p := filepath.Join(dir, filepath.FromSlash(e.FileName))
		if e.Localization != 0 {
			p += fmt.Sprintf(".%d", e.Localization)
		}

		if data, err := os.ReadFile(p); err == nil {
			a.Files[key(e.FileName, e.Localization)] = data
		}
	}
}

func (lr *LocaleRegistry) Register(code string, id int16) {
	lr.m[code] = id
}

func (lr *LocaleRegistry) Lookup(code string) (int16, bool) {
	id, ok := lr.m[code]
	return id, ok
}

func (lr *LocaleRegistry) parseLocale(name string) (string, int16) {
	ext := filepath.Ext(name)
	if len(ext) <= 1 {
		return name, 0
	}

	n, err := strconv.Atoi(ext[1:])
	if err != nil {
		return name, 0
	}

	for _, id := range lr.m {
		if int16(n) == id {
			return name[:len(name)-len(ext)], int16(n)
		}
	}

	return name, 0
}

func NewFilter(lr *LocaleRegistry, codes, archs []string) (*Filter, error) {
	f := &Filter{archs: archs}

	if len(codes) > 0 {
		f.locales = make(map[int16]struct{}, len(codes))

		for _, code := range codes {
			id, ok := lr.Lookup(code)
			if !ok || id == 0 {
				return nil, fmt.Errorf("unknown locale code %q", code)
			}

			f.locales[id] = struct{}{}
		}
	}

	return f, nil
}

func DefaultLocaleRegistry() *LocaleRegistry {
	return &LocaleRegistry{m: map[string]int16{
		"en":  17509,
		"unk": 26952,
	}}
}

func defaultIndex() *Index {
	return &Index{
		Header: Header{
			PatchType: 1,
			EndToken:  endToken,
		},
	}
}

func (f *Filter) allows(e *Entry) bool {
	if f == nil {
		return true
	}

	return f.allowsLocale(e.Localization) && f.allowsArch(e)
}

func (f *Filter) allowsLocale(loc int16) bool {
	if f == nil || f.locales == nil || loc == 0 {
		return true
	}

	_, ok := f.locales[loc]

	return ok
}

func (f *Filter) allowsArch(e *Entry) bool {
	if f == nil || len(f.archs) == 0 {
		return true
	}

	if e.UsedInX86 && e.UsedInX64 {
		return true
	}

	if e.UsedInX64 {
		return slices.Contains(f.archs, "x64")
	}

	if e.UsedInX86 {
		return slices.Contains(f.archs, "x86")
	}

	return true
}

func key(name string, loc int16) string {
	if loc == 0 {
		return name
	}

	return fmt.Sprintf("%s.%d", name, loc)
}

func encodedSize(idx *Index) int {
	n := encHeaderFields

	for _, p := range idx.Patterns {
		n += encPatternFlag + encPatternLen + utf16Len(p.Value)*rw.U16
	}

	n += encPatternTermi

	for _, f := range idx.Files {
		n += encFileNameLen + utf16Len(f.FileName)*rw.U16
		n += encUsedInX86 + encUsedInX64
		n += encLocalization
		n += encFileSize + encDatOffset
		n += encHash + encMore
	}

	return n
}

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}
