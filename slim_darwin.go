package main

import (
	"io/fs"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// The macOS calls slim needs and the standard library has no wrapper for. The
// numbers are from <sys/syscall.h>, the flags from <sys/clonefile.h>,
// <sys/stdio.h> and <sys/attr.h>.
const (
	sysGetattrlist  = 220
	sysClonefileat  = 462
	sysRenameatxNp  = 488
	atFDCWD         = -2
	cloneNoFollow   = 0x1
	cloneNoOwner    = 0x2
	renameSwap      = 0x2
	attrBitmapCount = 5
	attrCloneID     = 0x100 // ATTR_CMNEXT_CLONEID, asked for in forkattr
	attrCmnExtended = 0x20  // FSOPT_ATTR_CMN_EXTENDED
	attrNoFollow    = 0x1   // FSOPT_NOFOLLOW
	xattrNoFollow   = 0x1   // XATTR_NOFOLLOW
)

func twoPaths(num uintptr, a, b string, flags uintptr) error {
	pa, err := syscall.BytePtrFromString(a)
	if err != nil {
		return err
	}
	pb, err := syscall.BytePtrFromString(b)
	if err != nil {
		return err
	}
	cwd := atFDCWD
	_, _, errno := syscall.Syscall6(num, uintptr(cwd), uintptr(unsafe.Pointer(pa)), uintptr(cwd), uintptr(unsafe.Pointer(pb)), flags, 0)
	if errno != 0 {
		return errno
	}
	return nil
}

// cloneFile makes dst a copy-on-write clone of src. It fails, rather than
// copying, when the volume cannot clone or the two are on different volumes.
func cloneFile(src, dst string) error {
	return twoPaths(sysClonefileat, src, dst, cloneNoFollow|cloneNoOwner)
}

// swapFiles exchanges two files in one atomic step.
func swapFiles(a, b string) error { return twoPaths(sysRenameatxNp, a, b, renameSwap) }

// cloneID is equal for files that share all their blocks; 0 means unknown.
func cloneID(path string) uint64 {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return 0
	}
	attrs := struct {
		count, reserved                uint16
		common, volume, dir, file, ext uint32
	}{count: attrBitmapCount, ext: attrCloneID}
	var reply [12]byte // uint32 length, then the packed uint64
	_, _, errno := syscall.Syscall6(sysGetattrlist, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&reply)), unsafe.Sizeof(reply), attrCmnExtended|attrNoFollow, 0)
	if errno != 0 {
		return 0
	}
	var id uint64
	for i := range 8 {
		id |= uint64(reply[4+i]) << (8 * i)
	}
	return id
}

// plainFile is a regular file with one name and no special mode bits or macOS
// flags (locked, hidden…), so a clone with the same mode replaces it fully.
func plainFile(fi fs.FileInfo) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && fi.Mode()&^fs.ModePerm == 0 && st.Nlink == 1 && st.Flags == 0
}

// hasOwnAttrs reports extended attributes a clone would add or lose. macOS puts
// com.apple.provenance on nearly every file by itself; that one does not count.
func hasOwnAttrs(path string) bool {
	p, err := syscall.BytePtrFromString(path)
	if err != nil {
		return true
	}
	var buf [1024]byte
	n, _, errno := syscall.Syscall6(syscall.SYS_LISTXATTR, uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), xattrNoFollow, 0, 0)
	if errno != 0 {
		return true
	}
	for _, name := range strings.Split(string(buf[:n]), "\x00") {
		if name != "" && name != "com.apple.provenance" {
			return true
		}
	}
	return false
}

func diskSize(fi fs.FileInfo) int64 {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return st.Blocks * 512
	}
	return fi.Size()
}

// lockDir takes an exclusive lock on dir, or fails if another process has it.
func lockDir(dir string) (unlock func(), err error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, err
	}
	return func() { f.Close() }, nil
}
