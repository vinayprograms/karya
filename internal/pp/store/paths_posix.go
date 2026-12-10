//go:build linux || darwin

package store

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

func openDirectory(root, parent *os.File, name string) (*os.File, error) {
	directory, err := dir(parent, name)
	if err == nil {
		return directory, nil
	}
	handle, _, _, err := followLink(root, parent, name, unix.O_DIRECTORY, err)
	return handle, err
}

func openSource(root, parent *os.File, name string) (*os.File, *os.File, string, error) {
	handle, err := at(parent, name, unix.O_RDONLY)
	if err == nil {
		handle, err = checkedRegular(handle)
		return handle, nil, name, err
	}
	handle, destination, leaf, err := followLink(root, parent, name, unix.O_RDONLY, err)
	if err != nil {
		return nil, nil, "", err
	}
	handle, err = checkedRegular(handle)
	if err != nil {
		destination.Close()
		return nil, nil, "", err
	}
	return handle, destination, leaf, nil
}

func readSourceLink(parent *os.File) (string, error) {
	return readLink(parent, "README.md")
}

func readLink(parent *os.File, name string) (string, error) {
	var buffer [4096]byte
	size, err := unix.Readlinkat(fd(parent), name, buffer[:])
	if err != nil {
		return "", err
	}
	if size == 0 || size == len(buffer) {
		return "", ErrInvalid
	}
	return string(buffer[:size]), nil
}

func followLink(root, parent *os.File, name string, flags int, openErr error) (*os.File, *os.File, string, error) {
	link, err := readLink(parent, name)
	if err != nil {
		return nil, nil, "", openErr
	}
	stack := []*os.File{root}
	defer func() {
		for _, handle := range stack[1:] {
			handle.Close()
		}
	}()
	if !filepath.IsAbs(link) {
		relative, err := filepath.Rel(root.Name(), parent.Name())
		if err != nil || !filepath.IsLocal(relative) {
			return nil, nil, "", ErrInvalid
		}
		for component := range strings.SplitSeq(relative, "/") {
			if component == "." {
				continue
			}
			handle, err := dir(stack[len(stack)-1], component)
			if err != nil {
				return nil, nil, "", err
			}
			stack = append(stack, handle)
		}
		if identity(stack[len(stack)-1]) != identity(parent) {
			return nil, nil, "", ErrConflict
		}
	}
	components, err := linkComponents(root, link)
	if err != nil {
		return nil, nil, "", err
	}
	for links := 1; ; {
		current := stack[len(stack)-1]
		component := "."
		if len(components) > 0 {
			component, components = components[0], components[1:]
		}
		if component == ".." {
			if len(stack) == 1 {
				return nil, nil, "", ErrInvalid
			}
			current.Close()
			stack = stack[:len(stack)-1]
			continue
		}
		if (component == "" || component == ".") && len(components) > 0 {
			continue
		}
		if component == "" {
			component = "."
		}
		openFlags := flags
		if len(components) > 0 {
			openFlags = unix.O_DIRECTORY
		}
		handle, err := at(current, component, openFlags)
		if err == nil {
			if len(components) > 0 {
				stack = append(stack, handle)
				continue
			}
			if flags == unix.O_DIRECTORY {
				return handle, nil, "", nil
			}
			destination, err := dir(current, ".")
			if err != nil {
				handle.Close()
				return nil, nil, "", err
			}
			return handle, destination, component, nil
		}
		link, linkErr := readLink(current, component)
		if linkErr != nil {
			return nil, nil, "", err
		}
		links++
		if links > 40 {
			return nil, nil, "", ErrInvalid
		}
		if filepath.IsAbs(link) {
			for _, handle := range stack[1:] {
				handle.Close()
			}
			stack = stack[:1]
		}
		target, err := linkComponents(root, link)
		if err != nil {
			return nil, nil, "", err
		}
		components = append(target, components...)
	}
}

func linkComponents(root *os.File, link string) ([]string, error) {
	if filepath.IsAbs(link) {
		prefix := strings.TrimSuffix(root.Name(), "/")
		if link == prefix {
			return nil, nil
		}
		var ok bool
		link, ok = strings.CutPrefix(link, prefix+"/")
		if !ok {
			return nil, ErrInvalid
		}
	}
	return strings.Split(link, "/"), nil
}
