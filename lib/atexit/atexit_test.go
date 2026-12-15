package atexit

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"testing"
	"time"

	"github.com/artpar/rclone/lib/exitcode"
	"github.com/stretchr/testify/assert"
)

type fakeSignal struct{}

func (*fakeSignal) String() string {
	return "fake"
}

func (*fakeSignal) Signal() {
}

var _ os.Signal = (*fakeSignal)(nil)

func TestExitCode(t *testing.T) {
	switch runtime.GOOS {
	case "windows", "plan9":
		for _, i := range []os.Signal{
			os.Interrupt,
			os.Kill,
		} {
			assert.Equal(t, exitCode(i), exitcode.UncategorizedError)
		}

	default:
		// SIGINT (2) and SIGKILL (9) are portable numbers specified by POSIX.
		assert.Equal(t, exitCode(os.Interrupt), 128+2)
		assert.Equal(t, exitCode(os.Kill), 128+9)
	}

	// Never a real signal
	assert.Equal(t, exitCode(&fakeSignal{}), exitcode.UncategorizedError)
}

func TestEmbeddedSignalOwnership(t *testing.T) {
	if os.Getenv("RCLONE_TEST_EMBEDDED_SIGNAL") == "1" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		defer stop()
		Unregister(Register(func() {}))
		fmt.Println("ready")
		<-ctx.Done()
		// Keep the process alive while the host drains, so a competing
		// exit handler cannot race past a successful test.
		time.Sleep(100 * time.Millisecond)
		fmt.Println("host handled interrupt")
		return
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("sending an interrupt to a subprocess requires Unix signals")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestEmbeddedSignalOwnership$")
	cmd.Env = append(os.Environ(), "RCLONE_TEST_EMBEDDED_SIGNAL=1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	lines := bufio.NewScanner(pipe)
	if !lines.Scan() || lines.Text() != "ready" {
		t.Fatalf("embedded process did not become ready: %q", lines.Text())
	}
	if err := cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	handled := false
	for lines.Scan() {
		handled = handled || lines.Text() == "host handled interrupt"
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if !handled {
		t.Fatal("host did not handle the interrupt")
	}
}
