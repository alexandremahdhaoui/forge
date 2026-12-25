//go:build unit

// Copyright 2024 Alexandre Mahdhaoui
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package testenvstack

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/alexandremahdhaoui/forge/pkg/process"
)

const fakeService = `#!/bin/sh
echo "booting $HELLO_ADDR extra=$EXTRA"
echo "LISTENING 4321"
sleep 60
`

const nodeService = `#!/bin/sh
echo "booting $HELLO_ADDR"
echo "LISTENING 4321"
echo "LISTENING_GRPC 4322"
echo "LISTENING_UDP 4323"
sleep 60
`

const exitingService = `#!/bin/sh
echo "dying"
exit 3
`

const silentService = `#!/bin/sh
sleep 60
`

func writeBinary(t *testing.T, script string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "svc.sh")
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	return path
}

func TestParseListeningReadsTheSuffixAndThePortAndRefusesEverythingElse(t *testing.T) {
	tests := []struct {
		line   string
		suffix string
		port   int
	}{
		{line: "LISTENING 8080", suffix: "", port: 8080},
		{line: "  LISTENING 1  ", suffix: "", port: 1},
		{line: "LISTENING_GRPC 8081", suffix: "GRPC", port: 8081},
		{line: "LISTENING_UDP 8082", suffix: "UDP", port: 8082},
		{line: "LISTENING_ADMIN 8083", suffix: "ADMIN", port: 8083},
	}

	for _, tt := range tests {
		suffix, port, ok := ParseListening(tt.line)
		if !ok || suffix != tt.suffix || port != tt.port {
			t.Errorf("%q -> %q %d %v", tt.line, suffix, port, ok)
		}
	}

	for _, line := range []string{
		"", "LISTENING", "LISTENING x", "LISTENING 0", "LISTENING 70000", "listening 80",
		"LISTENING 80 more", "READY 80", "LISTENINGGRPC 80", "LISTENING_GRPC x", "LISTENING_UDP 0",
	} {
		if _, _, ok := ParseListening(line); ok {
			t.Errorf("%q must be refused", line)
		}
	}
}

func TestFindListeningPicksTheFirstPortOfEachSuffixOutOfMixedOutput(t *testing.T) {
	ports, ok := FindListening("starting\nwarn: something\nLISTENING 5555\nLISTENING_GRPC 5556\nLISTENING_UDP 5557\nLISTENING 6666\n")
	if !ok {
		t.Fatal("the bare port must be found")
	}

	if ports[""] != 5555 || ports["GRPC"] != 5556 || ports["UDP"] != 5557 {
		t.Errorf("got %+v", ports)
	}

	if _, ok := FindListening("starting\nstill starting\n"); ok {
		t.Error("output without the line must not match")
	}
}

func TestAServiceThatAnnouncesOnlyItsBarePortIsStillReady(t *testing.T) {
	ports, ok := FindListening("LISTENING 5555\n")
	if !ok || ports[""] != 5555 {
		t.Fatalf("got %+v %v", ports, ok)
	}

	if len(ports) != 1 {
		t.Errorf("a port nobody announced is absent, got %+v", ports)
	}
}

func TestAddressesCarryTheHttpSchemeOnEverySuffixButUdpBecauseUdpHasNone(t *testing.T) {
	env := Addresses("HELLO_URL", map[string]int{"": 4321, "GRPC": 4322, "UDP": 4323})

	want := map[string]string{
		"HELLO_URL":      "http://127.0.0.1:4321",
		"HELLO_URL_GRPC": "http://127.0.0.1:4322",
		"HELLO_URL_UDP":  "127.0.0.1:4323",
	}

	for key, value := range want {
		if env[key] != value {
			t.Errorf("%s is %q, want %q", key, env[key], value)
		}
	}

	if len(env) != len(want) {
		t.Errorf("env: %v", env)
	}
}

func TestEnvironmentLayersTheServiceEnvOverTheBaseAndForcesAFreePortOnTheDeclaredAddrEnv(t *testing.T) {
	t.Setenv("FROM_PARENT", "parent")

	env := Environment(map[string]string{"SHARED": "base", "HELLO_ADDR": "1.2.3.4:9"}, Service{Name: "hello", AddrEnv: "HELLO_ADDR", Env: map[string]string{"SHARED": "service", "HELLO_ADDR": "5.6.7.8:9"}})

	joined := strings.Join(env, "\n")

	for _, want := range []string{"FROM_PARENT=parent", "SHARED=service", "HELLO_ADDR=127.0.0.1:0"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q in:\n%s", want, joined)
		}
	}

	if strings.Contains(joined, "SHARED=base") || strings.Contains(joined, "HELLO_ADDR=1.2.3.4:9") || strings.Contains(joined, "HELLO_ADDR=5.6.7.8:9") {
		t.Errorf("an overridden value survived:\n%s", joined)
	}
}

func TestParsePidsReadsNamePidLinesAndRefusesGarbage(t *testing.T) {
	pids, err := ParsePids("hello 12\n\nworld 34\n")
	if err != nil || len(pids) != 2 || pids[0] != 12 || pids[1] != 34 {
		t.Errorf("got %v %v", pids, err)
	}

	if _, err := ParsePids("hello twelve\n"); err == nil {
		t.Error("a non numeric pid must be refused")
	}
}

func TestReadPidsReportsAMissingFile(t *testing.T) {
	if _, err := ReadPids(filepath.Join(t.TempDir(), "none")); err == nil {
		t.Error("a missing pid file must be reported")
	}
}

func TestStartReturnsThePortFromTheListeningLineAndStopEndsTheProcess(t *testing.T) {
	binary := writeBinary(t, fakeService)
	tmpDir := t.TempDir()

	started, err := Start(context.Background(), tmpDir, map[string]string{"EXTRA": "yes"}, Service{Name: "hello", Binary: binary, AddrEnv: "HELLO_ADDR", Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	if started.Discovered[""] != 4321 || started.PID <= 0 || started.LogPath != filepath.Join(tmpDir, "hello.log") {
		t.Errorf("started: %+v", started)
	}

	log, _ := os.ReadFile(started.LogPath)
	if !strings.Contains(string(log), "booting 127.0.0.1:0 extra=yes") {
		t.Errorf("log: %s", log)
	}

	if !process.Runs(started.PID) {
		t.Fatal("the service must outlive Start")
	}

	pidsPath := filepath.Join(tmpDir, PidsFileOf("hello"))
	if err := WritePids(pidsPath, []Started{started}); err != nil {
		t.Fatal(err)
	}

	pids, err := ReadPids(pidsPath)
	if err != nil || len(pids) != 1 || pids[0] != started.PID {
		t.Fatalf("pids: %v %v", pids, err)
	}

	Stop(pids, 2*time.Second)

	deadline := time.Now().Add(2 * time.Second)
	for process.Runs(started.PID) && time.Now().Before(deadline) {
		time.Sleep(pollInterval)
	}

	if process.Runs(started.PID) {
		t.Error("the service must be gone after Stop")
	}
}

func TestStartReturnsEveryPortAServiceAnnounces(t *testing.T) {
	binary := writeBinary(t, nodeService)

	started, err := Start(context.Background(), t.TempDir(), nil, Service{Name: "hello", Binary: binary, AddrEnv: "HELLO_ADDR", Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	defer Stop([]int{started.PID}, 2*time.Second)

	if started.Discovered[""] != 4321 || started.Discovered["GRPC"] != 4322 || started.Discovered["UDP"] != 4323 {
		t.Errorf("ports: %+v", started.Discovered)
	}

	if len(started.Allocated) != 0 {
		t.Errorf("a service that declares no ports gets none allocated, got %+v", started.Allocated)
	}
}

func TestStartReportsAProcessThatExitsBeforeListening(t *testing.T) {
	binary := writeBinary(t, exitingService)

	_, err := Start(context.Background(), t.TempDir(), nil, Service{Name: "dying", Binary: binary, Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "exited before printing LISTENING") {
		t.Errorf("got %v", err)
	}
}

func TestStartReportsATimeoutAndKillsTheSilentProcess(t *testing.T) {
	binary := writeBinary(t, silentService)

	_, err := Start(context.Background(), t.TempDir(), nil, Service{Name: "silent", Binary: binary, Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 300 * time.Millisecond})
	if err == nil || !strings.Contains(err.Error(), "no LISTENING line within") {
		t.Errorf("got %v", err)
	}
}

func TestStartReportsAMissingBinaryAndAnUnwritableLog(t *testing.T) {
	if _, err := Start(context.Background(), t.TempDir(), nil, Service{Name: "missing", Binary: "/nonexistent/binary", Ready: Ready{Kind: ReadyStdout}}); err == nil {
		t.Error("a missing binary must be reported")
	}

	if _, err := Start(context.Background(), filepath.Join(t.TempDir(), "nodir"), nil, Service{Name: "nolog", Binary: "/bin/sh", Ready: Ready{Kind: ReadyStdout}}); err == nil {
		t.Error("an unwritable log must be reported")
	}
}

func TestStartHonoursACancelledContext(t *testing.T) {
	binary := writeBinary(t, silentService)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := Start(ctx, t.TempDir(), nil, Service{Name: "silent", Binary: binary, Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "cancelled") {
		t.Errorf("got %v", err)
	}
}

func TestStopKillsTheGrandchildrenOfAServiceTooBecauseTheyShareItsGroup(t *testing.T) {
	tmpDir := t.TempDir()
	childPidPath := filepath.Join(tmpDir, "child.pid")
	binary := writeBinary(t, "#!/bin/sh\nsleep 60 &\necho $! > "+childPidPath+"\necho \"LISTENING 1\"\nwait\n")

	started, err := Start(context.Background(), tmpDir, nil, Service{Name: "parent", Binary: binary, AddrEnv: "PARENT_ADDR", Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(childPidPath)
	if err != nil {
		t.Fatal(err)
	}

	child, err := ParsePids(string(raw))
	if err != nil || len(child) != 1 || !process.Runs(child[0]) {
		t.Fatalf("child: %v %v", child, err)
	}

	Stop([]int{started.PID}, 2*time.Second)

	deadline := time.Now().Add(2 * time.Second)
	for (process.Runs(started.PID) || process.Runs(child[0])) && time.Now().Before(deadline) {
		time.Sleep(pollInterval)
	}

	if process.Runs(child[0]) {
		t.Error("the grandchild must be gone after Stop")
	}
}

func TestStopKillsEveryProcessOfTheGroupThatIgnoresTheRequest(t *testing.T) {
	tmpDir := t.TempDir()
	childPidPath := filepath.Join(tmpDir, "child.pid")
	binary := writeBinary(t, "#!/bin/sh\ntrap '' TERM\nsleep 60 &\necho $! > "+childPidPath+"\necho \"LISTENING 1\"\nwait\n")

	started, err := Start(context.Background(), tmpDir, nil, Service{Name: "stubborn", Binary: binary, AddrEnv: "STUBBORN_ADDR", Ready: Ready{Kind: ReadyStdout}, ReadyTimeout: 5 * time.Second})
	if err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(childPidPath)
	if err != nil {
		t.Fatal(err)
	}

	child, err := ParsePids(string(raw))
	if err != nil || len(child) != 1 || !process.Runs(child[0]) {
		t.Fatalf("child: %v %v", child, err)
	}

	t.Cleanup(func() { _ = syscall.Kill(child[0], syscall.SIGKILL) })

	const grace = 300 * time.Millisecond

	asked := time.Now()
	Stop([]int{started.PID}, grace)

	if took := time.Since(asked); took < grace {
		t.Errorf("Stop took %s, so the request ended the service and the test proves nothing", took)
	}

	for deadline := time.Now().Add(2 * time.Second); process.Runs(-started.PID) && time.Now().Before(deadline); {
		time.Sleep(pollInterval)
	}

	if process.Runs(-started.PID) || process.Runs(child[0]) {
		t.Error("a process of the group still runs after Stop")
	}
}

func TestStopDoesNotWaitForAZombie(t *testing.T) {
	service := exec.Command("sleep", "300")
	service.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	if err := service.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = service.Wait() })

	const grace = 5 * time.Second

	asked := time.Now()
	Stop([]int{service.Process.Pid}, grace)

	if took := time.Since(asked); took >= grace {
		t.Errorf("Stop took %s for a process that had ended", took)
	}
}

func TestStopSurvivesAPidThatIsAlreadyGone(t *testing.T) {
	Stop([]int{999999999}, 100*time.Millisecond)
}
