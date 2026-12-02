// Command fixffmpegdll renames the ffmpeg DLLs MyGo ships in its application
// directory, and the imports that name them, so that a third-party Media
// Foundation decoder installed on the machine does not bind its own ffmpeg
// DLLs to MyGo's copies.
//
// Windows resolves a DLL loaded by name to one already loaded in the process,
// whatever directory it came from. HEVC4K's avcodec-63.dll, loaded by its
// HEVC decoder MFT, imports avutil-61.dll: with MyGo's avutil-61.dll loaded
// from the application directory, the decoder ran its build against MyGo's
// avutil and corrupted the heap. The build renames MyGo's copies instead:
//
//	go run ./cmd/fixffmpegdll avcodec-63.dll avformat-63.dll swresample-7.dll
//
// It patches the import tables in place, and the build copies each DLL under
// its new name, which the linker then links against (see internal/gpudecode).
package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"os"
)

// renamed maps a DLL MyGo ships to the name it ships under.
var renamed = map[string]string{
	"avcodec-63.dll":   "mg-avcodec.dll",
	"avformat-63.dll":  "mg-avformat.dll",
	"avutil-61.dll":    "mg-avutil.dll",
	"swresample-7.dll": "mg-swresamp.dll",
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: fixffmpegdll file.dll...")
		os.Exit(2)
	}
	for _, path := range os.Args[1:] {
		if err := patch(path); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
			os.Exit(1)
		}
	}
}

// patch rewrites every import of one of the old names in the DLL at path.
func patch(path string) error {
	f, err := pe.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	var imports, exports pe.DataDirectory
	switch h := f.OptionalHeader.(type) {
	case *pe.OptionalHeader64:
		imports = h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_IMPORT]
		exports = h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT]
	case *pe.OptionalHeader32:
		imports = h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_IMPORT]
		exports = h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT]
	default:
		return fmt.Errorf("unknown optional header")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// The name of the DLL in its export table is the name the linker writes
	// into the imports of what links against it.
	if exports.VirtualAddress != 0 && exports.Size != 0 {
		if off, ok := rvaOffset(f, exports.VirtualAddress+12); ok && off+4 <= uint32(len(data)) {
			nameRVA := binary.LittleEndian.Uint32(data[off : off+4])
			if err := renameAt(data, f, nameRVA, path); err != nil {
				return err
			}
		}
	}
	// The descriptors end with one of zeros.
	for i := uint32(0); imports.VirtualAddress != 0 && imports.Size != 0; i += 20 {
		off, ok := rvaOffset(f, imports.VirtualAddress+i)
		if !ok || off+20 > uint32(len(data)) {
			return fmt.Errorf("import descriptor at %#x is outside the file", imports.VirtualAddress+i)
		}
		desc := data[off : off+20]
		if bytes.Equal(desc, make([]byte, 20)) {
			break
		}
		nameRVA := binary.LittleEndian.Uint32(desc[12:16])
		if nameRVA == 0 {
			continue
		}
		if err := renameAt(data, f, nameRVA, path); err != nil {
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// renameAt renames the DLL an import or export directory names at rva.
func renameAt(data []byte, f *pe.File, rva uint32, path string) error {
	off, ok := rvaOffset(f, rva)
	if !ok || off >= uint32(len(data)) {
		return fmt.Errorf("DLL name at %#x is outside the file", rva)
	}
	end := bytes.IndexByte(data[off:], 0)
	if end < 0 {
		return fmt.Errorf("DLL name at %#x has no end", rva)
	}
	name := string(data[off : off+uint32(end)])
	newName, ok := renamed[name]
	if !ok {
		return nil
	}
	if len(newName) > len(name) {
		return fmt.Errorf("%s does not fit in the DLL name %s", newName, name)
	}
	copy(data[off:], newName)
	for j := off + uint32(len(newName)); j < off+uint32(len(name)); j++ {
		data[j] = 0
	}
	fmt.Printf("%s: %s -> %s (rva %#x)\n", path, name, newName, rva)
	return nil
}

// rvaOffset returns the file offset of rva, from a section.
func rvaOffset(f *pe.File, rva uint32) (uint32, bool) {
	for _, s := range f.Sections {
		if rva >= s.VirtualAddress && rva < s.VirtualAddress+s.VirtualSize {
			return s.Offset + rva - s.VirtualAddress, true
		}
	}
	return 0, false
}
