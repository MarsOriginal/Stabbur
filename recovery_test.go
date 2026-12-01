package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRecoveryIdentifiesOnlyItsAbandonedPartial(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		t.Skip("native birth identity is unavailable")
	}
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	child := exec.Command(os.Args[0], "-test.run=^$")
	if err := child.Run(); err != nil {
		t.Fatal(err)
	}
	ended := child.ProcessState.Pid()
	for _, tc := range []struct {
		label, letter                           string
		register, active, changed, otherMachine bool
	}{
		{"abandoned", "a", true, false, false, false},
		{"in progress", "b", true, true, false, false},
		{"unknown file", "c", false, false, false, false},
		{"different identity", "d", true, false, true, false},
		{"another machine", "e", true, false, false, true},
	} {
		t.Run(tc.label, func(t *testing.T) {
			nonce := strings.Repeat(tc.letter, 24)
			name := ".stabbur-part-" + nonce
			f, err := s.root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if tc.register {
				record, err := s.recordPartial(nonce, f)
				if err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(record)
				if err != nil {
					t.Fatal(err)
				}
				var owner partialOwner
				if err := json.Unmarshal(data, &owner); err != nil {
					t.Fatal(err)
				}
				if !tc.active {
					owner.PID = ended
				}
				if tc.changed {
					owner.Birth = "another physical file"
				}
				if tc.otherMachine {
					owner.Host += ".elsewhere"
				}
				data, err = json.Marshal(owner)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(record, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := f.WriteString("unfinished bytes"); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			s.recoverParts()
			_, err = s.root.Lstat(name)
			if tc.label == "abandoned" {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("abandoned partial remained, stat error %v", err)
				}
			} else if err != nil {
				t.Fatalf("unowned or active file was touched: %v", err)
			}
		})
	}
}

func TestNativeHiddenFileExcludedFromListAndDownload(t *testing.T) {
	folder := testFolder(t)
	s := openTestStore(t, folder)
	defer s.close()
	const name = "local-settings.txt"
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, []byte("private settings"), 0600); err != nil {
		t.Fatal(err)
	}
	var hide *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		hide = exec.Command("chflags", "hidden", path)
	case "windows":
		hide = exec.Command("attrib", "+H", path)
	default:
		t.Skip("no platform hidden flag")
	}
	if output, err := hide.CombinedOutput(); err != nil {
		t.Fatalf("set native flag: %v %s", err, output)
	}
	host := testCaller{store: s, admin: true}
	if files := host.state(t).Files; len(files) != 0 {
		t.Fatalf("listed native hidden file: %v", files)
	}
	checkStatus(t, host.download(name), 404)
}
