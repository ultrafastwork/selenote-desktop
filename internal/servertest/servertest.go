// Package servertest runs the real sync server, from the repository beside this one, for tests.
package servertest

import (
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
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

// inWSL starts the server in a Linux of WSL. It stops when its input ends, as killing wsl.exe would leave it running there.
const inWSL = `d=$(mktemp -d) || exit 1
cp "$1" "$d/server" && chmod +x "$d/server" || exit 1
"$d/server" -addr "$2" -db "$d/server.db" & p=$!
cat > /dev/null
kill $p; wait $p; rm -rf "$d"`

// Start runs a server with an empty database until the test ends and returns its address. With SELENOTE_SERVER_WSL it runs in the WSL distribution of that name. It skips the test when that repository is missing.
func Start(t *testing.T) string {
	t.Helper()
	dir, err := serverDir()
	must(t, err)
	if _, err := os.Stat(filepath.Join(dir, "go.mod")); err != nil {
		t.Skip("needs the selenote-server repository beside this one")
	}
	exe := filepath.Join(t.TempDir(), "server")
	distro := os.Getenv("SELENOTE_SERVER_WSL")
	if runtime.GOOS == "windows" && distro == "" {
		exe += ".exe"
	}
	build := exec.Command("go", "build", "-o", exe, "./cmd/selenote-server")
	build.Dir = dir
	if distro != "" {
		build.Env = append(os.Environ(), "GOOS=linux", "GOARCH=amd64", "CGO_ENABLED=0")
	}
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build server: %v\n%s", err, out)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	addr := l.Addr().String()
	l.Close()
	cmd := exec.Command(exe, "-addr", addr, "-db", filepath.Join(t.TempDir(), "server.db"))
	stop := func() { cmd.Process.Kill(); cmd.Wait() }
	if distro != "" {
		there := "/mnt/" + strings.ToLower(exe[:1]) + filepath.ToSlash(exe[2:])
		cmd = exec.Command("wsl.exe", "-d", distro, "--exec", "bash", "-c", inWSL, "server", there, addr)
		in, err := cmd.StdinPipe()
		must(t, err)
		stop = func() { in.Close(); cmd.Wait() }
	}
	cmd.Stderr = t.Output()
	must(t, cmd.Start())
	t.Cleanup(stop)
	base := "http://" + addr
	for range 100 {
		if res, err := http.Get(base + "/healthz"); err == nil {
			res.Body.Close()
			return base
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("the server did not start")
	return ""
}
