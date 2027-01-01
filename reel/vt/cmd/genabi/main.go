// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.

// Command genabi writes abi.gen.go from libghostty-vt's type manifest, the
// document ghostty_type_json returns, which it reads from stdin.
//
// "task vt:generate" runs it. By hand, run it from the vt directory, after
// vt.generated.go exists:
//
//	go run ./cmd/genabi < ghostty-vt.json
//
// The embedded module has only the manifest's hash, so that it doesn't carry
// 76 KB nothing reads at run time. The image build/Dockerfile makes has the
// manifest at /ghostty-vt.json. The generator refuses one whose hash is not
// the module's.
package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"go/format"
	"hash/fnv"
	"io"
	"os"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"getsteep.dev/steep/reel/vt/internal/wasmvt"
)

const outPath = "internal/wasmvt/abi.gen.go"

func main() {
	raw, sum := readManifest()
	var doc manifest
	if err := json.Unmarshal(raw, &doc); err != nil {
		fatal(err)
	}
	if doc.Schema != 1 {
		fatal(fmt.Errorf("unsupported ghostty_type_json schema %d", doc.Schema))
	}
	if doc.ABI.Endian != "little" || doc.ABI.PointerSize != 4 || doc.ABI.UsizeSize != 4 {
		fatal(fmt.Errorf("abi is %s pointer %d usize %d, generator expects wasm32 little-endian", doc.ABI.Endian, doc.ABI.PointerSize, doc.ABI.UsizeSize))
	}

	var buf bytes.Buffer
	fmt.Fprintf(&buf, `%s

package wasmvt

// Layout of the libghostty-vt C ABI baked into this module.
//
// Source is ghostty_type_json (include/ghostty/vt/types.h), library
// %s. ABIHash is the FNV-1a 64 hash of that document, which the module
// returns from ghostty_type_json_hash. Regenerate with "task vt:generate".
// These are compile-time constants, so the host does not parse the manifest
// at runtime.
const (
	ABISchema         = %d
	ABILibraryVersion = %q
	ABIHash           = uint64(%#x)
	ABIPointerSize    = %d
	ABIUsizeSize      = %d
	ABIMaxAlignment   = %d
)
`, header, doc.LibraryVersion, doc.Schema, doc.LibraryVersion, sum, doc.ABI.PointerSize, doc.ABI.UsizeSize, doc.ABI.MaxAlign)

	names := make([]string, 0, len(doc.Types))
	for name := range doc.Types {
		names = append(names, name)
	}
	slices.Sort(names)

	taken := map[string]string{}
	var sizes, fields, bitFields, enums bytes.Buffer
	var keyCases []string
	for _, name := range names {
		desc := doc.Types[name]
		if desc.Kind == "enum" && desc.Underlying != "" && desc.Underlying != "i32" {
			fatal(fmt.Errorf("%s underlying %s, want i32", name, desc.Underlying))
		}
		sizeName := claim(taken, name+"Size", "Size"+goIdent(name))
		fmt.Fprintf(&sizes, "\t%s = %d\n", sizeName, desc.Size)

		fieldNames := make([]string, 0, len(desc.Fields))
		for field := range desc.Fields {
			fieldNames = append(fieldNames, field)
		}
		slices.Sort(fieldNames)
		for _, field := range fieldNames {
			info := desc.Fields[field]
			offName := claim(taken, name+"."+field+".off", goIdent(name, field)+"Off")
			fmt.Fprintf(&fields, "\t%s = %d\n", offName, info.Offset)
		}

		bitNames := make([]string, 0, len(desc.Bits))
		for field := range desc.Bits {
			bitNames = append(bitNames, field)
		}
		slices.Sort(bitNames)
		for _, field := range bitNames {
			info := desc.Bits[field]
			if info.Width < 1 || info.Lsb < 0 || info.Lsb+info.Width > desc.Size*8 {
				fatal(fmt.Errorf("%s.%s bits %d+%d outside %d bytes", name, field, info.Lsb, info.Width, desc.Size))
			}
			shiftName := claim(taken, name+"."+field+".shift", goIdent(name, field)+"Shift")
			maskName := claim(taken, name+"."+field+".mask", goIdent(name, field)+"Mask")
			fmt.Fprintf(&bitFields, "\t%s = %d\n", shiftName, info.Lsb)
			fmt.Fprintf(&bitFields, "\t%s = %#x\n", maskName, (uint64(1)<<info.Width-1)<<info.Lsb)
		}

		valueNames := make([]string, 0, len(desc.Values))
		for value := range desc.Values {
			valueNames = append(valueNames, value)
		}
		slices.Sort(valueNames)
		for _, value := range valueNames {
			ident := claim(taken, name+"."+value, goIdent(name, value))
			fmt.Fprintf(&enums, "\t%s int32 = %d\n", ident, desc.Values[value])
			if name == "GhosttyKey" {
				keyCases = append(keyCases, fmt.Sprintf("\tcase %q:\n\t\treturn %s\n", value, ident))
			}
		}
	}

	buf.WriteString("\nconst (\n")
	buf.Write(sizes.Bytes())
	buf.WriteString(")\n\nconst (\n")
	buf.Write(fields.Bytes())
	buf.WriteString(")\n\n// Bit fields of packed types: a field's value is\n// (v & Mask) >> Shift.\nconst (\n")
	buf.Write(bitFields.Bytes())
	buf.WriteString(")\n\nconst (\n")
	buf.Write(enums.Bytes())
	buf.WriteString(")\n\n")
	buf.WriteString(`// KeyByName returns the GhosttyKey enum value for a manifest name
// such as "ENTER". An unknown name panics. Key codes arrive as strings
// from the caller, so this is the one enum that stays a lookup.
func KeyByName(name string) int32 {
	switch name {
`)
	for _, line := range keyCases {
		buf.WriteString(line)
	}
	buf.WriteString("\tdefault:\n\t\tpanic(\"vt: missing enum GhosttyKey.\" + name)\n\t}\n}\n")

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		fatal(err)
	}
	if err = os.WriteFile(outPath, formatted, 0o644); err != nil { //nolint:gosec // G306: generated source is not a secret
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "wrote %s (%d bytes, %d types)\n", outPath, len(formatted), len(names))
}

// readManifest returns the manifest on stdin and its hash, which has to be the
// one the module was built with.
func readManifest() (raw []byte, sum uint64) {
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		fatal(err)
	}
	hash := fnv.New64a()
	_, _ = hash.Write(raw)
	sum = hash.Sum64()
	module := uint64(wasmvt.New().Xghostty_type_json_hash()) //nolint:gosec // G115: wasm has no unsigned results
	if sum != module {
		fatal(fmt.Errorf("manifest hash is %#x, and the module's is %#x: they are from different builds", sum, module))
	}
	return raw, sum
}

type manifest struct {
	Schema         int    `json:"schema"`
	LibraryVersion string `json:"library_version"`
	ABI            struct {
		Endian      string `json:"endian"`
		PointerSize int    `json:"pointer_size"`
		UsizeSize   int    `json:"usize_size"`
		MaxAlign    int    `json:"max_alignment"`
	} `json:"abi"`
	Types map[string]typeDesc `json:"types"`
}

type typeDesc struct {
	Kind       string               `json:"kind"`
	Size       int                  `json:"size"`
	Underlying string               `json:"underlying"`
	Fields     map[string]fieldDesc `json:"fields"`
	Bits       map[string]bitDesc   `json:"bits"`
	Values     map[string]int32     `json:"values"`
}

// bitDesc is one field of a packed type, Width bits from bit Lsb of the
// underlying integer.
type bitDesc struct {
	Lsb   int `json:"lsb"`
	Width int `json:"width"`
}

type fieldDesc struct {
	Offset int `json:"offset"`
	Size   int `json:"size"`
}

func claim(taken map[string]string, key, ident string) string {
	if !identOK(ident) {
		fatal(fmt.Errorf("invalid go name %q for %s", ident, key))
	}
	if prev, ok := taken[ident]; ok {
		fatal(fmt.Errorf("name %s used by %s and %s", ident, prev, key))
	}
	taken[ident] = key
	return ident
}

func identOK(name string) bool {
	if name == "" || keyword(name) {
		return false
	}
	r, w := utf8.DecodeRuneInString(name)
	if !unicode.IsLetter(r) {
		return false
	}
	for _, r := range name[w:] {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func keyword(name string) bool {
	switch name {
	case "break", "default", "func", "interface", "select", "case", "defer", "go", "map", "struct",
		"chan", "else", "goto", "package", "switch", "const", "fallthrough", "if", "range", "type",
		"continue", "for", "import", "return", "var":
		return true
	default:
		return false
	}
}

// goIdent joins a Ghostty type name with a field or enum value.
// The Ghostty prefix is dropped. GhosttyString + len → StringLen.
// NO_VALUE → NoValue. Type sizes use a Size prefix: SizeString.
func goIdent(parts ...string) string {
	var b strings.Builder
	for i, part := range parts {
		if i == 0 {
			part = strings.TrimPrefix(part, "Ghostty")
			b.WriteString(part)
			continue
		}
		for word := range strings.SplitSeq(part, "_") {
			if word == "" {
				continue
			}
			b.WriteString(camel(word))
		}
	}
	return b.String()
}

func camel(word string) string {
	lower := strings.ToLower(word)
	r, size := utf8.DecodeRuneInString(lower)
	return string(unicode.ToUpper(r)) + lower[size:]
}

const header = `// Copyright (c) Liam Stanley <liam@liam.sh>. All rights reserved. Use of
// this source code is governed by the MIT license that can be found in
// the LICENSE file.
//
// Code generated by cmd/genabi. DO NOT EDIT.`

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "genabi: %s\n", err)
	os.Exit(1)
}
