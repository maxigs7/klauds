package fslink

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

const (
	foldCase     = true
	copyFallback = true

	ioReparseTagMountPoint = 0xA0000003
	fsctlSetReparsePoint   = 0x000900A4
)

// linkDir creates a junction (mount point reparse point): works without Developer Mode or elevation.
func (Linker) linkDir(target, link string) (Kind, error) {
	if strings.HasPrefix(target, `\\`) {
		return 0, fmt.Errorf("junctions cannot point at network paths: %s", target)
	}

	if err := os.Mkdir(link, 0o750); err != nil {
		return 0, err
	}

	if err := setMountPoint(link, filepath.Clean(target)); err != nil {
		_ = os.Remove(link)

		return 0, fmt.Errorf("junction %s -> %s: %w", link, target, err)
	}

	return Junction, nil
}

func setMountPoint(link, target string) error {
	name, err := windows.UTF16PtrFromString(link)
	if err != nil {
		return err
	}

	h, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(h) //nolint:errcheck // best effort

	buf := mountPointBuffer(target)

	var returned uint32

	return windows.DeviceIoControl(h, fsctlSetReparsePoint, &buf[0], uint32(len(buf)), nil, 0, &returned, nil) // #nosec G115 -- buffer is a few KB
}

// mountPointBuffer builds a REPARSE_DATA_BUFFER for IO_REPARSE_TAG_MOUNT_POINT:
// tag, data length, reserved, then substitute and print name offsets/lengths and both names, NUL-terminated.
func mountPointBuffer(target string) []byte {
	sub := utf16.Encode([]rune(`\??\` + target))
	prn := utf16.Encode([]rune(target))

	names := make([]uint16, 0, len(sub)+len(prn)+2)
	names = append(names, sub...)
	names = append(names, 0)
	names = append(names, prn...)
	names = append(names, 0)

	const headers = 8 // four uint16 offsets/lengths

	dataLen := headers + 2*len(names)
	buf := make([]byte, 8+dataLen)

	le := binary.LittleEndian
	le.PutUint32(buf[0:], ioReparseTagMountPoint)
	le.PutUint16(buf[4:], uint16(dataLen))         // #nosec G115 -- bounded by MAX_PATH-sized names
	le.PutUint16(buf[8:], 0)                       // substitute name offset
	le.PutUint16(buf[10:], uint16(2*len(sub)))     // #nosec G115 -- as above
	le.PutUint16(buf[12:], uint16(2*(len(sub)+1))) // #nosec G115 -- print name offset
	le.PutUint16(buf[14:], uint16(2*len(prn)))     // #nosec G115 -- as above

	for i, c := range names {
		le.PutUint16(buf[16+2*i:], c)
	}

	return buf
}

// isJunction: Go reports a junction as ModeIrregular (phase 0, S4); Readlink resolves it.
func isJunction(path string, st fs.FileInfo) bool {
	if st.Mode()&fs.ModeIrregular == 0 {
		return false
	}

	_, err := os.Readlink(path)

	return err == nil
}
