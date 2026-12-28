package scratch

import (
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const dirFlags = unix.O_DIRECTORY | unix.O_NOFOLLOW | unix.O_CLOEXEC

// Walk one component at a time, including newly created components. All
// subsequent operations are relative to pinned directories, never full paths.
func openParent(root string) (*os.File, error) {
	fd, err := unix.Open("/", dirFlags, 0)
	if err != nil {
		return nil, err
	}
	for _, part := range strings.Split(strings.TrimPrefix(root, "/"), "/") {
		if part == "" {
			continue
		}
		next, err := unix.Openat(fd, part, dirFlags, 0)
		if err == unix.ENOENT {
			err = unix.Mkdirat(fd, part, 0700)
			if err == nil || err == unix.EEXIST {
				next, err = unix.Openat(fd, part, dirFlags, 0)
			}
		}
		unix.Close(fd)
		if err != nil {
			return nil, err
		}
		fd = next
	}
	return os.NewFile(uintptr(fd), root), nil
}

func acquire(parent *os.File, name string, create bool) (*os.File, error) {
	base := int(parent.Fd())
	lock := unix.LOCK_EX | unix.LOCK_NB
	if create {
		if err := unix.Mkdirat(base, name, 0700); err != nil {
			return nil, err
		}
		// A concurrent scanner may briefly hold the as-yet unmarked directory.
		lock = unix.LOCK_EX
	}
	fd, err := unix.Openat(base, name, dirFlags, 0)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err == nil {
		if st.Uid != uint32(os.Geteuid()) || st.Mode&0777 != 0700 {
			err = errUnsafe
		} else {
			err = unix.Flock(fd, lock)
		}
	}
	if err != nil {
		unix.Close(fd)
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

func child(dir *os.File, name string, create bool) (*os.File, error) {
	flags := unix.O_CLOEXEC | unix.O_NOFOLLOW | unix.O_NONBLOCK
	switch {
	case create:
		flags |= unix.O_CREAT | unix.O_EXCL | unix.O_WRONLY
	case name != marker:
		flags |= unix.O_PATH // Do not open a device or FIFO for I/O.
	default:
		var st unix.Stat_t
		if err := unix.Fstatat(int(dir.Fd()), name, &st, unix.AT_SYMLINK_NOFOLLOW); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG {
			return nil, errUnsafe
		}
	}
	fd, err := unix.Openat(int(dir.Fd()), name, flags, 0600)
	if err != nil {
		return nil, err
	}
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil || st.Mode&unix.S_IFMT != unix.S_IFREG ||
		st.Nlink != 1 || st.Uid != uint32(os.Geteuid()) {
		unix.Close(fd)
		return nil, errUnsafe
	}
	return os.NewFile(uintptr(fd), name), nil
}

func validateDirectory(parent, dir *os.File) error {
	_, err := checkIdentity(parent, dir)
	return err
}

// Recheck the pinned inode at the original name. unlinkat never follows a
// final symlink, and AT_REMOVEDIR cannot remove a nonempty replacement.
func checkIdentity(parent, f *os.File) (int, error) {
	var held, current unix.Stat_t
	if err := unix.Fstat(int(f.Fd()), &held); err != nil {
		return 0, err
	}
	if err := unix.Fstatat(int(parent.Fd()), f.Name(), &current, unix.AT_SYMLINK_NOFOLLOW); err != nil {
		return 0, err
	}
	if held.Dev != current.Dev || held.Ino != current.Ino {
		return 0, errUnsafe
	}
	if held.Mode&unix.S_IFMT == unix.S_IFDIR {
		return unix.AT_REMOVEDIR, nil
	}
	if held.Nlink != 1 {
		return 0, errUnsafe
	}
	return 0, nil
}

func remove(parent, f *os.File) error {
	flags, err := checkIdentity(parent, f)
	if err != nil {
		return err
	}
	return unix.Unlinkat(int(parent.Fd()), f.Name(), flags)
}
