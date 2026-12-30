package spell

import (
	"cmp"
	"fmt"
	"runtime"
	"slices"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// The methods of the COM interfaces, by their place in the table. Every interface starts with the three of IUnknown.
const (
	release             = 2
	supportedLanguages  = 3 // of ISpellCheckerFactory
	createChecker       = 5
	checkText           = 4 // of ISpellChecker
	suggest             = 5
	next                = 3 // of IEnumString and IEnumSpellingError
	mostSuggestions     = 6
	inProcessServer     = 1
	nativeDisplayName   = 0x73 // LOCALE_SNATIVEDISPLAYNAME
	sOK                 = 0
	multithreadedObject = 0
)

var (
	classFactory     = windows.GUID{Data1: 0x7ab36653, Data2: 0x1796, Data3: 0x484b, Data4: [8]byte{0xbd, 0xfa, 0xe7, 0x4f, 0x1d, 0xb7, 0xc1, 0xdc}}
	interfaceFactory = windows.GUID{Data1: 0x8e018a9d, Data2: 0x2415, Data3: 0x4677, Data4: [8]byte{0xbf, 0x08, 0x79, 0x4e, 0xa6, 0x1f, 0x94, 0xbb}}

	createInstance = windows.NewLazySystemDLL("ole32.dll").NewProc("CoCreateInstance")
	localeInfo     = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetLocaleInfoEx")
)

// object is what a COM pointer points to.
type object struct{ table *[32]uintptr }

//go:uintptrescapes
func (o *object) call(method int, args ...uintptr) uintptr {
	r, _, _ := syscall.SyscallN(o.table[method], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	return r
}

func failed(result uintptr) bool { return int32(result) < 0 }

// checker does all its work on one thread, which COM was started for.
type checker struct {
	start sync.Once
	jobs  chan func()

	factory  *object
	fail     error
	checkers map[string]*object // by language, nil for one that Windows has not
}

// New returns the computer's spell checker.
func New() Checker { return &checker{jobs: make(chan func()), checkers: map[string]*object{}} }

// do runs f on the checker's thread.
func (c *checker) do(f func() error) error {
	c.start.Do(func() {
		go func() {
			runtime.LockOSThread()
			windows.CoInitializeEx(0, multithreadedObject) // what fails here fails below too
			if r, _, _ := createInstance.Call(uintptr(unsafe.Pointer(&classFactory)), 0, inProcessServer, uintptr(unsafe.Pointer(&interfaceFactory)), uintptr(unsafe.Pointer(&c.factory))); failed(r) || c.factory == nil {
				c.fail = ErrUnavailable
			}
			for job := range c.jobs {
				job()
			}
		}()
	})
	done := make(chan error)
	c.jobs <- func() {
		if c.fail != nil {
			done <- c.fail
			return
		}
		done <- f()
	}
	return <-done
}

// texts reads an IEnumString to its end or to the most wanted, and releases it.
func texts(from *object, most int) (out []string) {
	defer from.call(release)
	for len(out) < most {
		var text *uint16
		if from.call(next, 1, uintptr(unsafe.Pointer(&text)), 0) != sOK || text == nil {
			break
		}
		out = append(out, windows.UTF16PtrToString(text))
		windows.CoTaskMemFree(unsafe.Pointer(text))
	}
	return out
}

func (c *checker) Languages() (out []Language, err error) {
	err = c.do(func() error {
		var list *object
		if r := c.factory.call(supportedLanguages, uintptr(unsafe.Pointer(&list))); failed(r) || list == nil {
			return fmt.Errorf("spell checker: languages: %#x", uint32(r))
		}
		for _, tag := range texts(list, 1000) {
			out = append(out, Language{Tag: tag, Name: nameOf(tag)})
		}
		mark(out, own())
		slices.SortFunc(out, func(a, b Language) int { return cmp.Compare(a.Name, b.Name) })
		return nil
	})
	return out, err
}

// own are the languages in the user's settings of Windows, where some are without a country.
func own() []string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International\User Profile`, registry.QUERY_VALUE)
	if err != nil {
		return nil
	}
	defer k.Close()
	tags, _, _ := k.GetStringsValue("Languages")
	return tags
}

func nameOf(tag string) string {
	name, err := windows.UTF16PtrFromString(tag)
	if err != nil {
		return tag
	}
	var out [128]uint16
	if n, _, _ := localeInfo.Call(uintptr(unsafe.Pointer(name)), nativeDisplayName, uintptr(unsafe.Pointer(&out[0])), uintptr(len(out))); n == 0 {
		return tag
	}
	return windows.UTF16ToString(out[:])
}

// in returns the checkers of the languages that Windows has.
func (c *checker) in(languages []string) (out []*object, err error) {
	for _, tag := range languages {
		found, ok := c.checkers[tag]
		if !ok {
			name, err := windows.UTF16PtrFromString(tag)
			if err != nil {
				return nil, err
			}
			if r := c.factory.call(createChecker, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&found))); failed(r) {
				found = nil
			}
			c.checkers[tag] = found
		}
		if found != nil {
			out = append(out, found)
		}
	}
	return out, nil
}

func knows(in *object, word *uint16) (bool, error) {
	var errors *object
	if r := in.call(checkText, uintptr(unsafe.Pointer(word)), uintptr(unsafe.Pointer(&errors))); failed(r) || errors == nil {
		return false, fmt.Errorf("spell checker: %#x", uint32(r))
	}
	defer errors.call(release)
	var one *object
	if errors.call(next, uintptr(unsafe.Pointer(&one))) != sOK || one == nil {
		return true, nil
	}
	one.call(release)
	return false, nil
}

func (c *checker) Wrong(languages, words []string) (out []string, err error) {
	// A few at a time, so that a long note does not keep suggestions waiting.
	for part := range slices.Chunk(words, 200) {
		if err := c.do(func() error {
			in, err := c.in(languages)
			if err != nil || len(in) == 0 {
				return err // without a language nothing is wrong
			}
			for _, word := range part {
				text, err := windows.UTF16PtrFromString(word)
				if err != nil {
					continue
				}
				wrong := true
				for _, one := range in {
					ok, err := knows(one, text)
					if err != nil {
						return err
					}
					if ok {
						wrong = false
						break
					}
				}
				if wrong {
					out = append(out, word)
				}
			}
			return nil
		}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (c *checker) Suggest(languages []string, word string) (out []string, err error) {
	text, err := windows.UTF16PtrFromString(word)
	if err != nil {
		return nil, err
	}
	err = c.do(func() error {
		in, err := c.in(languages)
		if err != nil {
			return err
		}
		var lists [][]string
		for _, one := range in {
			var list *object
			if r := one.call(suggest, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(&list))); !failed(r) && list != nil {
				lists = append(lists, texts(list, mostSuggestions))
			}
		}
		out = mix(lists, mostSuggestions)
		return nil
	})
	return out, err
}
