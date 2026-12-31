// Package servertest runs the real sync server, from the repository beside this one, for tests.
package servertest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// serverDir is found from this file, as tests run in their own package's directory.
func serverDir() (string, error) {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Abs(filepath.Join(filepath.Dir(file), "../../../selenote-server"))
}

// inWSL works with the server in a Linux of WSL as it is told, line by line, and answers each with ok or not. It ends with its input, as killing wsl.exe would leave the server running there.
const inWSL = `d=$(mktemp -d) || exit 1
trap 'rm -rf "$d"' EXIT
cp "$1" "$d/server" && chmod +x "$d/server" && cd "$d" || exit 1
addr=$2; shift 2; p=
while read -r do name; do
	case $do in
	start) ./server -addr "$addr" -db server.db "$@" $name < /dev/null > /dev/null & p=$!; true;;
	stop) kill -9 $p; wait $p 2> /dev/null; p=; true;;
	backup) ./server -db server.db -backup "$name" < /dev/null > /dev/null;;
	restore) ./server -db server.db -restore "$name" < /dev/null > /dev/null;;
	copy) rm -f server.db-wal server.db-shm; cp "$name" server.db;;
	esac && echo ok || echo no
done
[ -n "$p" ] && { kill $p; wait $p; }`

// given has the addresses of all servers so far. Windows can give a port again before the server that it was meant for listens there.
var given sync.Map

// Server is a server that a test can stop, back up and put back to a backup.
type Server struct {
	Base string // its address, which stays the same

	t     *testing.T
	exe   string
	dir   string // of its database
	addr  string
	flags []string
	extra []string // for as long as Again says
	cmd   *exec.Cmd

	// Those of a server in WSL.
	in  io.WriteCloser
	out *bufio.Scanner
}

// Start runs a server with an empty database until the test ends and returns its address. With SELENOTE_SERVER_WSL it runs in the WSL distribution of that name. It skips the test when that repository is missing.
func Start(t *testing.T) string {
	t.Helper()
	return Run(t).Base
}

// Run is Start for a test that does more with the server.
func Run(t *testing.T, flags ...string) *Server {
	t.Helper()
	dir, err := serverDir()
	must(t, err)
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Skip("needs the selenote-server repository beside this one")
	}
	return run(t, dir, os.Getenv("SELENOTE_SERVER_WSL"), flags)
}

// RunOld is Run for an older server, from the checkout of its repository in the folder that SELENOTE_OLD_SERVER_DIR names. It skips the test without one.
func RunOld(t *testing.T, flags ...string) *Server {
	t.Helper()
	dir := os.Getenv("SELENOTE_OLD_SERVER_DIR")
	if dir == "" {
		t.Skip("no older server")
	}
	return run(t, dir, "", flags)
}

func run(t *testing.T, dir, distro string, flags []string) *Server {
	t.Helper()
	s := &Server{t: t, exe: filepath.Join(t.TempDir(), "server"), dir: t.TempDir(), flags: flags}
	if runtime.GOOS == "windows" && distro == "" {
		s.exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", s.exe, "./cmd/selenote-server")
	build.Dir = dir
	if distro != "" {
		build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	}
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build server: %v\n%s", err, out)
	}
	var err error
	for taken := true; taken; {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		must(t, err)
		s.addr = l.Addr().String()
		l.Close()
		_, taken = given.LoadOrStore(s.addr, true)
	}
	s.Base = "http://" + s.addr
	if distro != "" {
		there := "/mnt/" + strings.ToLower(s.exe[:1]) + filepath.ToSlash(s.exe[2:])
		cmd := exec.Command("wsl.exe", append([]string{"-d", distro, "--exec", "bash", "-c", inWSL, "server", there, s.addr}, flags...)...)
		cmd.Stderr = t.Output()
		s.in, err = cmd.StdinPipe()
		must(t, err)
		out, err := cmd.StdoutPipe()
		must(t, err)
		s.out = bufio.NewScanner(out)
		must(t, cmd.Start())
		t.Cleanup(func() { s.in.Close(); cmd.Wait() })
	} else {
		t.Cleanup(func() {
			if s.cmd != nil {
				s.Stop()
			}
		})
	}
	s.Start()
	return s
}

// do has the script in WSL do something.
func (s *Server) do(what, name string) error {
	if _, err := fmt.Fprintln(s.in, what, name); err != nil {
		return err
	}
	if !s.out.Scan() || s.out.Text() != "ok" {
		return errors.New("the server in WSL did not " + what)
	}
	return nil
}

// Start runs the server again after Stop.
func (s *Server) Start() {
	s.t.Helper()
	if s.in != nil {
		must(s.t, s.do("start", strings.Join(s.extra, " ")))
	} else {
		s.cmd = exec.Command(s.exe, append([]string{"-addr", s.addr, "-db", filepath.Join(s.dir, "server.db")}, slices.Concat(s.flags, s.extra)...)...)
		s.cmd.Stderr = s.t.Output()
		must(s.t, s.cmd.Start())
	}
	for range 200 {
		if res, err := http.Get(s.Base + "/healthz"); err == nil {
			res.Body.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	s.t.Fatal("the server did not start")
}

// Again kills the server and runs it again with these flags beside those of Run, until the next Again. No flag may have a space.
func (s *Server) Again(flags ...string) {
	s.t.Helper()
	s.Stop()
	s.extra = flags
	s.Start()
}

// Stop ends the server without a warning, as a crash would.
func (s *Server) Stop() {
	s.t.Helper()
	if s.in != nil {
		must(s.t, s.do("stop", ""))
		return
	}
	s.cmd.Process.Kill()
	s.cmd.Wait()
	s.cmd = nil
}

func (s *Server) command(flag, name string) error {
	if s.in != nil {
		return s.do(strings.TrimPrefix(flag, "-"), name)
	}
	cmd := exec.Command(s.exe, "-db", filepath.Join(s.dir, "server.db"), flag, filepath.Join(s.dir, name))
	cmd.Stderr = s.t.Output()
	return cmd.Run()
}

// Backup writes a backup of that name, also while the server runs.
func (s *Server) Backup(name string) { s.t.Helper(); must(s.t, s.command("-backup", name)) }

// Restore puts the server back to a backup with the command for it, and runs it again.
func (s *Server) Restore(name string) {
	s.t.Helper()
	if err := s.command("-restore", name); err == nil {
		s.t.Fatal("a running server was restored")
	}
	s.Stop()
	must(s.t, s.command("-restore", name))
	s.Start()
}

// CopyBack puts a backup in the place of the database without the command.
func (s *Server) CopyBack(name string) {
	s.t.Helper()
	s.Stop()
	if s.in != nil {
		must(s.t, s.do("copy", name))
	} else {
		db := filepath.Join(s.dir, "server.db")
		os.Remove(db + "-wal")
		os.Remove(db + "-shm")
		raw, err := os.ReadFile(filepath.Join(s.dir, name))
		must(s.t, err)
		must(s.t, os.WriteFile(db, raw, 0o600))
	}
	s.Start()
}
