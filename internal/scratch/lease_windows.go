package scratch

import (
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	share    = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE
	traverse = windows.FILE_READ_ATTRIBUTES | windows.SYNCHRONIZE
)

// Pin each component, rejecting junctions as well as symlinks. All opens below
// the volume root use a single name relative to an existing directory handle.
func openParent(root string) (*os.File, error) {
	base := filepath.VolumeName(root) + `\`
	path, err := windows.UTF16PtrFromString(base)
	if err != nil {
		return nil, err
	}
	access := uint32(traverse)
	if base == root {
		access |= windows.FILE_LIST_DIRECTORY
	}
	h, err := windows.CreateFile(path, access, share|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	for rest := strings.TrimPrefix(root, base); rest != ""; {
		var part string
		part, rest, _ = strings.Cut(rest, `\`)
		if rest == "" {
			access |= windows.FILE_LIST_DIRECTORY
		}
		next, err := relative(h, part, access, windows.FILE_OPEN_IF, windows.FILE_DIRECTORY_FILE, nil)
		windows.CloseHandle(h)
		if err != nil {
			return nil, err
		}
		h = next
	}
	return os.NewFile(uintptr(h), root), nil
}

func relative(parent windows.Handle, name string, access, disposition, kind uint32, sd *windows.SECURITY_DESCRIPTOR) (windows.Handle, error) {
	u, err := windows.NewNTUnicodeString(name)
	if err != nil {
		return 0, err
	}
	oa := windows.OBJECT_ATTRIBUTES{RootDirectory: parent, ObjectName: u, SecurityDescriptor: sd}
	oa.Length = uint32(unsafe.Sizeof(oa))
	if disposition == windows.FILE_OPEN_IF {
		oa.Attributes = windows.OBJ_CASE_INSENSITIVE // User-supplied parent components only.
	}
	var h windows.Handle
	var status windows.IO_STATUS_BLOCK
	options := kind | windows.FILE_OPEN_REPARSE_POINT | windows.FILE_SYNCHRONOUS_IO_NONALERT
	err = windows.NtCreateFile(&h, access, &oa, &status, nil, 0, share, disposition, options, 0, 0)
	if err != nil {
		return 0, err
	}
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &info); err != nil ||
		info.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_DEVICE) != 0 ||
		(kind == windows.FILE_NON_DIRECTORY_FILE && info.NumberOfLinks != 1) {
		windows.CloseHandle(h)
		return 0, errUnsafe
	}
	return h, nil
}

func privateACL() (*windows.SECURITY_DESCRIPTOR, error) {
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		return nil, err
	}
	sid := user.User.Sid.String()
	// Do not inherit a shared temp root's grants. Children inherit this ACL.
	return windows.SecurityDescriptorFromString("O:" + sid + "D:P(A;OICI;FA;;;" + sid + ")")
}

// DELETE access without FILE_SHARE_DELETE is an exclusive directory lease:
// a second acquire, rename or deletion fails until this handle closes (also
// on process death). This does not restrict opens of files within the directory.
func acquire(parent *os.File, name string, create bool) (*os.File, error) {
	var sd *windows.SECURITY_DESCRIPTOR
	disposition := uint32(windows.FILE_OPEN)
	if create {
		var err error
		sd, err = privateACL()
		if err != nil {
			return nil, err
		}
		disposition = windows.FILE_CREATE
	}
	h, err := relative(windows.Handle(parent.Fd()), name, windows.FILE_GENERIC_READ|windows.DELETE,
		disposition, windows.FILE_DIRECTORY_FILE, sd)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

func validateDirectory(_ *os.File, dir *os.File) error {
	want, err := privateACL()
	if err != nil {
		return err
	}
	got, err := windows.GetSecurityInfo(windows.Handle(dir.Fd()), windows.SE_FILE_OBJECT,
		windows.OWNER_SECURITY_INFORMATION|windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	if acl := got.String(); acl == "" || acl != want.String() {
		return errUnsafe
	}
	return nil
}

func child(dir *os.File, name string, create bool) (*os.File, error) {
	access := uint32(windows.FILE_GENERIC_READ | windows.DELETE)
	disposition := uint32(windows.FILE_OPEN)
	if create {
		access |= windows.FILE_GENERIC_WRITE
		disposition = windows.FILE_CREATE
	}
	h, err := relative(windows.Handle(dir.Fd()), name, access, disposition, windows.FILE_NON_DIRECTORY_FILE, nil)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

func remove(_ *os.File, f *os.File) error {
	// FILE_DISPOSITION_INFO.DeleteFile = TRUE. No path is resolved again.
	deleteFile := byte(1)
	return windows.SetFileInformationByHandle(windows.Handle(f.Fd()), windows.FileDispositionInfo, &deleteFile, 1)
}
