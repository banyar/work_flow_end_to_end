package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
)

// up starts the systems `check` finds down that can be started locally:
// the MySQL and RT docker containers (docker start; RT's web server is
// started inside its container with docker exec), the criteria mock
// (docker run -d), noc_automation, the rtutil consumer, the criteria UI and
// pipeline_report (built from source into the run folder and started in the
// background). Everything
// already running is left alone. down stops only what up started.

const (
	defaultRunDir     = ".run"
	defaultMySQLCtr   = "rt_local_dev_mariadb_10.4-local"
	defaultRTCtr      = "rt_local_dev_rt_5.0"
	mockContainer     = "node-red-criteria-mock"
	mockImage         = "mockoon/cli:9.9.0"
	startWait         = 30 * time.Second
	rtutilSettleDelay = 3 * time.Second
	rtServerLog       = "/tmp/rt-server.log" // inside the RT container
)

type upOptions struct {
	envPath, nocEnvPath, nocDir, rtutilDir string
	mockPort, mockData, runDir             string
	uiAddr, criteriaDir, selfDir           string
	reportDir                              string
	mode, rtutilConfigFlag, rtutilConfig   string
	mysqlContainer, rtContainer            string
}

// background is a process up starts and down stops.
type background struct {
	name    string // also the binary, pid and log file name in runDir
	srcDir  string // go build runs here
	pkg     string // package to build
	workDir string // the process runs here
	args    []string
	env     []string                   // extra environment for build and run
	stamp   string                     // recorded in runDir/<name>.config; a different stamp on the next up restarts it
	configs []string                   // files read only at startup; editing one after the start restarts it
	ready   func(context.Context) bool // nil: alive after a short settle delay is enough
	readyAs string                     // what ready means, for the output line
}

func upFlags(name string, stderr io.Writer) (*flag.FlagSet, *upOptions) {
	o := &upOptions{}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.envPath, "env", ".env", "")
	fs.StringVar(&o.nocEnvPath, "noc-env", defaultNOCEnv, "")
	fs.StringVar(&o.nocDir, "noc-dir", "", "")
	fs.StringVar(&o.rtutilDir, "rtutil-dir", "", "")
	fs.StringVar(&o.mockPort, "mock-port", defaultMockPort, "")
	fs.StringVar(&o.mockData, "mock-data", "criteria/mockoon-criteria.json", "")
	fs.StringVar(&o.runDir, "run-dir", defaultRunDir, "")
	fs.StringVar(&o.uiAddr, "ui-addr", defaultServeAddr, "")
	fs.StringVar(&o.criteriaDir, "criteria", defaultCriteriaDir, "")
	fs.StringVar(&o.reportDir, "report-dir", defaultReportDir, "")
	fs.StringVar(&o.mode, "mode", defaultMode, "")
	fs.StringVar(&o.rtutilConfigFlag, "rtutil-config", "", "")
	fs.StringVar(&o.mysqlContainer, "mysql-container", defaultMySQLCtr, "")
	fs.StringVar(&o.rtContainer, "rt-container", defaultRTCtr, "")
	fs.Usage = func() { fmt.Fprintln(stderr, usage) }
	return fs, o
}

func (o *upOptions) services(cfg Config, cfgErr error) []background {
	return []background{
		{name: "noc_automation", srcDir: o.nocDir, pkg: "./frontiir", workDir: o.nocDir, configs: o.nocConfigs(),
			ready:   func(c context.Context) bool { return checkAPI(c, cfg, cfgErr).Level == levelOK },
			readyAs: "healthcheck OK"},
		{name: "rtutil", srcDir: o.rtutilDir, pkg: ".", workDir: o.rtutilDir,
			args: []string{"--config", o.rtutilConfig, "ticket", "kafka-remote-resolve"}, stamp: o.rtutilConfig,
			configs: []string{o.rtutilConfig}},
		{name: "criteria_ui", srcDir: o.selfDir, pkg: ".", workDir: o.selfDir,
			args: []string{"serve", "--env", o.envPath, "--addr", o.uiAddr, "--criteria", o.criteriaDir,
				"--noc-env", o.nocEnvPath, "--mock-port", o.mockPort, "--run-dir", o.runDir},
			configs: []string{o.envPath, o.nocEnvPath}, // the acceptance page reads RT_TOKEN etc. from the noc env
			ready:   func(c context.Context) bool { return checkUI(c, o.uiAddr).Level == levelOK },
			readyAs: "http://" + o.uiAddr + " answering"},
		{name: "pipeline_report", srcDir: o.reportDir, pkg: ".", workDir: o.reportDir,
			args:    []string{"--env", filepath.Join(o.reportDir, ".env")},
			configs: []string{filepath.Join(o.reportDir, ".env")},
			env:     []string{"GOWORK=off"}, // standalone module, not in any go.work
			ready:   func(c context.Context) bool { return checkReport(c, o.reportDir).Level == levelOK },
			readyAs: "http://" + reportAddr(o.reportDir) + " answering"},
	}
}

func runUp(args []string, stdout, stderr io.Writer) int {
	fs, o := upFlags("up", stderr)
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if err := o.absolutize(); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 3
	}
	unlock, err := lockUpDown(o.runDir, "up")
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	defer unlock()

	fmt.Fprintf(stdout, "rt_web_ui up   MODE=%s\n  noc_automation %s\n  rtutil         %s\n  rtutil config  %s\n  run folder     %s\n\n",
		o.mode, o.nocDir, o.rtutilDir, o.rtutilConfig, o.runDir)

	cfg, cfgErr := LoadConfig(o.envPath)
	noc, nocErr := godotenv.Read(o.nocEnvPath)
	svc := o.services(cfg, cfgErr)
	ctx := context.Background()
	probe := func(c checkFunc) checkResult {
		cctx, cancel := context.WithTimeout(ctx, checkTimeout)
		defer cancel()
		return c(cctx)
	}

	steps := []struct {
		name  string
		check checkFunc
		start func() (string, error)
	}{
		{"MySQL", func(c context.Context) checkResult { return checkMySQL(c, cfg, cfgErr) },
			func() (string, error) { return o.startContainer(o.mysqlContainer) }},
		{"RT REST2", func(c context.Context) checkResult { return checkRTREST(c, noc, nocErr, o.nocEnvPath) },
			func() (string, error) { return o.startRT(noc) }},
		{"Node-RED mock", func(c context.Context) checkResult { return checkMock(c, o.mockPort) },
			o.startMock},
		{"noc_automation", func(c context.Context) checkResult { return checkAPI(c, cfg, cfgErr) },
			func() (string, error) { return o.startBackground(svc[0]) }},
		{"rtutil consumer", checkRtutil,
			func() (string, error) { return o.startBackground(svc[1]) }},
		{"Criteria UI", func(c context.Context) checkResult { return checkUI(c, o.uiAddr) },
			func() (string, error) { return o.startBackground(svc[2]) }},
		{"pipeline_report", func(c context.Context) checkResult { return checkReport(c, o.reportDir) },
			func() (string, error) { return o.startBackground(svc[3]) }},
	}
	// A process up started is restarted when it runs with another config
	// (MODE) or a file it reads only at startup changed since.
	for _, b := range svc {
		if reason := o.restartReason(b); reason != "" {
			fmt.Fprintf(stdout, " ↻ %-17s %s → restarting\n", b.name, reason)
			o.stopBackground(b)
		}
	}

	failed := 0
	for _, s := range steps {
		r := probe(s.check)
		switch r.Level {
		case levelOK:
			fmt.Fprintf(stdout, " ✔ %-17s already running\n", s.name)
			continue
		case levelSkip: // config needed to probe it is missing; starting blind could be wrong
			fmt.Fprintf(stdout, " - %-17s %s\n", s.name, r.Detail)
			continue
		}
		fmt.Fprintf(stdout, " … %-17s starting\n", s.name)
		detail, err := s.start()
		if err != nil {
			failed++
			fmt.Fprintf(stdout, " ✘ %-17s %v\n", s.name, err)
			continue
		}
		fmt.Fprintf(stdout, " ▶ %-17s %s\n", s.name, detail)
	}
	fmt.Fprintf(stdout, " - %-17s cannot be started from here (remote brokers)\n", "Kafka")

	fmt.Fprintln(stdout)
	code := runCheck([]string{"--env", o.envPath, "--noc-env", o.nocEnvPath, "--mock-port", o.mockPort,
		"--ui-addr", o.uiAddr, "--report-dir", o.reportDir,
		"--mode", o.mode, "--rtutil-dir", o.rtutilDir, "--rtutil-config", o.rtutilConfig, "--run-dir", o.runDir}, stdout, stderr)
	if failed > 0 && code == 0 {
		code = 1
	}

	// Everything up manages must still be running now: a warning in the check
	// above (e.g. the mock stopped by a make down that ran at the same time)
	// would otherwise end make up with exit 0.
	var gone []string
	for _, s := range steps {
		if r := probe(s.check); r.Level != levelOK && r.Level != levelSkip {
			gone = append(gone, s.name)
			fmt.Fprintf(stdout, " ✘ %-17s not running at the end of make up: %s\n", s.name, r.Detail)
			if fix := upFix[s.name]; fix != "" {
				fmt.Fprintf(stdout, "   %-17s → %s\n", "", fix)
			}
		}
	}
	if len(gone) > 0 {
		fmt.Fprintf(stdout, "\nmake up did not finish: %s not running. Run the fix above (or make up again) and make check.\n", strings.Join(gone, ", "))
		code = 1
	}
	return code
}

// upFix is what to run when a system make up manages is down at the end.
var upFix = map[string]string{
	"Node-RED mock":   "make criteria-mock-up  (stopped again right after it started? another make down may have run at the same time)",
	"noc_automation":  "make logs S=noc_automation",
	"rtutil consumer": "make logs S=rtutil",
	"Criteria UI":     "make logs S=criteria_ui",
	"pipeline_report": "make logs S=pipeline_report",
	"MySQL":           "docker start <mysql container> · make check",
	"RT REST2":        "make up again · make check",
}

// lockUpDown makes make up and make down take turns: run at the same time
// (two terminals, or a second "make down && make up" before the first ended),
// a down can stop what an up just started, as happened to the criteria mock.
// The lock is an flock on runDir/updown.lock, released when the process ends.
func lockUpDown(runDir, what string) (func(), error) {
	path := filepath.Join(runDir, "updown.lock")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		holder, _ := os.ReadFile(path)
		f.Close()
		return nil, fmt.Errorf("another make up / make down is running (%s) — wait for it to finish, then run make %s again",
			strings.TrimSpace(string(holder)), what)
	}
	f.Truncate(0)
	fmt.Fprintf(f, "make %s · pid %d · since %s", what, os.Getpid(), time.Now().Format("15:04:05"))
	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}

func runDown(args []string, stdout, stderr io.Writer) int {
	fs, o := upFlags("down", stderr)
	if err := fs.Parse(args); err != nil {
		return 3
	}
	if err := o.absolutize(); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 3
	}
	unlock, err := lockUpDown(o.runDir, "down")
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}
	defer unlock()
	fmt.Fprintln(stdout, "rt_web_ui down (only what make up started)")
	for _, b := range o.services(Config{}, nil) {
		if detail := o.stopBackground(b); detail != "" {
			fmt.Fprintf(stdout, " ■ %-17s %s\n", b.name, detail)
		} else {
			fmt.Fprintf(stdout, " - %-17s not started by make up\n", b.name)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "docker", "stop", mockContainer).CombinedOutput()
	switch {
	case err == nil:
		fmt.Fprintf(stdout, " ■ %-17s stopped (docker %s)\n", "Node-RED mock", mockContainer)
	case strings.Contains(string(out), "No such container"):
		fmt.Fprintf(stdout, " - %-17s not running\n", "Node-RED mock")
	default:
		fmt.Fprintf(stdout, " ✘ %-17s %s\n", "Node-RED mock", strings.TrimSpace(string(out)))
	}
	fmt.Fprintf(stdout, " - %-17s left running (shared docker containers)\n", "MySQL / RT")
	return 0
}

// absolutize resolves every path against the current folder so the
// background processes, which run elsewhere, see the same files.
func (o *upOptions) absolutize() error {
	if o.nocDir == "" {
		o.nocDir = filepath.Dir(o.nocEnvPath)
	}
	wd, err := os.Getwd()
	if err != nil {
		return err
	}
	o.selfDir = wd
	for _, p := range []*string{&o.envPath, &o.nocEnvPath, &o.nocDir, &o.rtutilDir, &o.mockData, &o.runDir, &o.criteriaDir, &o.reportDir} {
		if *p == "" {
			continue
		}
		abs, err := filepath.Abs(*p)
		if err != nil {
			return err
		}
		*p = abs
	}
	if o.rtutilDir == "" {
		o.rtutilDir = filepath.Join(filepath.Dir(o.nocDir), "remote-resolved-queue-transfer")
	}
	cfgPath, err := rtutilConfigPath(o.rtutilDir, o.mode, o.rtutilConfigFlag)
	if err != nil {
		return err
	}
	o.rtutilConfig = cfgPath
	return os.MkdirAll(o.runDir, 0o755)
}

func (o *upOptions) startContainer(name string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	state, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Status}}", name).Output()
	if err != nil {
		return "", fmt.Errorf("docker container %s not found → docker container ကို ကိုယ်တိုင် စစ်ပါ", name)
	}
	if s := strings.TrimSpace(string(state)); s == "running" {
		if hint := detachedHint(ctx, name); hint != "" {
			return "", errors.New(hint)
		}
		return "", fmt.Errorf("container %s is running but not answering → docker logs %s", name, name)
	}
	// docker start can leave the container running without its network when
	// a host port is busy, and still report the error.
	out, err := exec.CommandContext(ctx, "docker", "start", name).CombinedOutput()
	if hint := detachedHint(ctx, name); hint != "" {
		return "", errors.New(hint)
	}
	if err != nil {
		return "", fmt.Errorf("docker start %s: %s", name, strings.TrimSpace(string(out)))
	}
	return "started (docker start " + name + ")", nil
}

// detachedHint explains how to recover a running container that has no
// network or none of its published ports, which happens when a host port was
// busy when it started; docker restart does not fix that, a recreate does.
func detachedHint(ctx context.Context, name string) string {
	out, err := exec.CommandContext(ctx, "docker", "inspect", "-f",
		`{{.State.Status}}|{{.HostConfig.NetworkMode}}|{{len .NetworkSettings.Networks}}|{{len .NetworkSettings.Ports}}|`+
			`{{range $p, $b := .HostConfig.PortBindings}}{{range $b}}{{.HostPort}} {{end}}{{end}}|`+
			`{{index .Config.Labels "com.docker.compose.project.working_dir"}}|{{index .Config.Labels "com.docker.compose.service"}}`,
		name).Output()
	if err != nil {
		return ""
	}
	f := strings.Split(strings.TrimSpace(string(out)), "|")
	if len(f) != 7 || f[0] != "running" {
		return ""
	}
	hostPorts := strings.Fields(f[4])
	noNetwork := f[2] == "0" && f[1] != "none"
	noPorts := len(hostPorts) > 0 && f[3] == "0"
	if !noNetwork && !noPorts {
		return ""
	}
	fix := "docker container ကို recreate လုပ်ပါ"
	if f[5] != "" && f[6] != "" {
		fix = fmt.Sprintf("cd %s && docker compose up -d --force-recreate --no-deps --no-build %s", f[5], f[6])
	}
	busy := ""
	if len(hostPorts) > 0 {
		busy = fmt.Sprintf(" (host port %s was busy when it started? → ss -ltnp | grep :%s)",
			strings.Join(hostPorts, ", "), hostPorts[0])
	}
	return fmt.Sprintf("container %s is running without its network/ports%s → %s", name, busy, fix)
}

// startRT starts the RT container if needed and then RT's web server inside
// it: the container's entrypoint is tail -f /dev/null, so docker start alone
// leaves port 8084 answering EOF.
func (o *upOptions) startRT(noc map[string]string) (string, error) {
	name := o.rtContainer
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	state, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Status}}", name).Output()
	if err != nil {
		return "", fmt.Errorf("docker container %s not found → docker container ကို ကိုယ်တိုင် စစ်ပါ", name)
	}
	var done []string
	if strings.TrimSpace(string(state)) != "running" {
		if _, err := o.startContainer(name); err != nil {
			return "", err
		}
		done = append(done, "docker start")
	} else if hint := detachedHint(ctx, name); hint != "" {
		return "", errors.New(hint)
	}

	top, err := exec.CommandContext(ctx, "docker", "top", name, "-o", "pid,args").Output()
	if err != nil {
		return "", fmt.Errorf("docker top %s: %v", name, err)
	}
	if strings.Contains(string(top), "rt-server") {
		return "", fmt.Errorf("rt-server is running in %s but not answering → docker exec %s tail %s", name, name, rtServerLog)
	}
	cmd := `exec /opt/rt5/sbin/rt-server --port "${RT_WEB_PORT:-8084}" >` + rtServerLog + ` 2>&1`
	if out, err := exec.CommandContext(ctx, "docker", "exec", "-d", name, "sh", "-c", cmd).CombinedOutput(); err != nil {
		return "", fmt.Errorf("docker exec %s rt-server: %s", name, lastLine(out))
	}
	done = append(done, "rt-server")

	waited, err := waitFor(func(c context.Context) bool { return checkRTREST(c, noc, nil, "").Level == levelOK })
	if err != nil {
		return "", fmt.Errorf("rt-server started but RT REST2 did not answer within %s → docker exec %s tail %s", startWait, name, rtServerLog)
	}
	return fmt.Sprintf("started (%s in %s) · answering after %s · log %s", strings.Join(done, " + "), name, waited, rtServerLog), nil
}

func (o *upOptions) startMock() (string, error) {
	if _, err := os.Stat(o.mockData); err != nil {
		return "", fmt.Errorf("%s not found", o.mockData)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute) // first run pulls the image
	defer cancel()
	if state, err := exec.CommandContext(ctx, "docker", "inspect", "-f", "{{.State.Status}}", mockContainer).Output(); err == nil {
		return "", fmt.Errorf("container %s exists (%s) but does not answer on :%s → make criteria-mock-stop",
			mockContainer, strings.TrimSpace(string(state)), o.mockPort)
	}
	out, err := exec.CommandContext(ctx, "docker", "run", "-d", "--rm", "--name", mockContainer,
		"-p", "127.0.0.1:"+o.mockPort+":3002", "-v", o.mockData+":/data/mock.json:ro",
		mockImage, "--data", "/data/mock.json", "--port", "3002",
		"--admin-api-token", mockAdminToken(), "--max-transaction-logs", "5000").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("docker run: %s", lastLine(out))
	}
	waited, err := waitFor(func(c context.Context) bool { return checkMock(c, o.mockPort).Level == levelOK })
	if err != nil {
		return "", fmt.Errorf("started but CRIT20 did not answer within %s → docker logs %s", startWait, mockContainer)
	}
	return fmt.Sprintf("started (docker %s) · answering after %s", mockContainer, waited), nil
}

func (o *upOptions) startBackground(b background) (string, error) {
	if st, err := os.Stat(b.srcDir); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s not found → NOC_ROOT=<NocAutomationCodeMerge path>", b.srcDir)
	}
	if b.stamp != "" {
		if _, err := os.Stat(b.stamp); err != nil {
			return "", fmt.Errorf("%s not found → .rtutil.json မှ copy ပြီး ဖြည့်ပါ: %s", b.stamp, rtutilRequiredKeys)
		}
	}
	if pid, ok := o.livePID(b); ok {
		return "", fmt.Errorf("already started by make up (pid %d) but not ready → tail -f %s", pid, o.logPath(b))
	}
	bin := filepath.Join(o.runDir, b.name)
	build := exec.Command("go", "build", "-o", bin, b.pkg)
	build.Dir = b.srcDir
	workEnv := goWorkEnv(b.srcDir)
	build.Env = append(append(os.Environ(), b.env...), workEnv...)
	if out, err := build.CombinedOutput(); err != nil {
		return "", fmt.Errorf("go build failed in %s:\n%s", b.srcDir, indent(out))
	}

	logFile, err := os.OpenFile(o.logPath(b), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return "", err
	}
	defer logFile.Close()
	fmt.Fprintf(logFile, "\n=== %s started by make up at %s ===\n", b.name, time.Now().Format(time.RFC3339))
	if len(workEnv) > 0 {
		fmt.Fprintf(logFile, "=== built with GOWORK=off: the go.work in %s names a module folder this machine does not have ===\n", b.srcDir)
	}
	cmd := exec.Command(bin, b.args...)
	cmd.Dir = b.workDir
	cmd.Env = append(os.Environ(), b.env...)
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // keep running after make exits
	if err := cmd.Start(); err != nil {
		return "", err
	}
	pid := cmd.Process.Pid
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	if err := os.WriteFile(o.pidPath(b), []byte(strconv.Itoa(pid)), 0o644); err != nil {
		return "", err
	}
	if b.stamp != "" {
		os.WriteFile(o.stampPath(b), []byte(b.stamp), 0o644)
	}

	ready, settle := b.ready, time.Duration(0)
	if ready == nil {
		ready, settle = func(context.Context) bool { return true }, rtutilSettleDelay
	}
	select {
	case <-time.After(settle):
	case err := <-exited:
		os.Remove(o.pidPath(b))
		os.Remove(o.stampPath(b))
		return "", fmt.Errorf("exited right away (%v) → %s:\n%s", err, o.logPath(b), indent(tail(o.logPath(b), 8)))
	}
	waited, err := waitFor(func(c context.Context) bool {
		select {
		case <-exited:
			return false
		default:
			return ready(c)
		}
	})
	if err != nil {
		return "", fmt.Errorf("pid %d not ready within %s → %s:\n%s", pid, startWait, o.logPath(b), indent(tail(o.logPath(b), 8)))
	}
	if b.readyAs != "" {
		return fmt.Sprintf("started · pid %d · %s after %s · log %s", pid, b.readyAs, waited, o.relLog(b)), nil
	}
	return fmt.Sprintf("started · pid %d · log %s", pid, o.relLog(b)), nil
}

// stopBackground stops a process only if its pid file points at the binary
// up built, so a process the user started by hand is never touched.
func (o *upOptions) stopBackground(b background) string {
	pid, ok := o.livePID(b)
	if !ok {
		os.Remove(o.pidPath(b))
		return ""
	}
	p, _ := os.FindProcess(pid)
	p.Signal(syscall.SIGTERM)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && p.Signal(syscall.Signal(0)) == nil {
		time.Sleep(200 * time.Millisecond)
	}
	how := "stopped"
	if p.Signal(syscall.Signal(0)) == nil {
		p.Signal(syscall.SIGKILL)
		how = "killed (did not stop within 5s)"
	}
	os.Remove(o.pidPath(b))
	os.Remove(o.stampPath(b))
	return fmt.Sprintf("%s · pid %d", how, pid)
}

// livePID reads the pid file and confirms the process is still the binary
// up started (pids get reused).
func (o *upOptions) livePID(b background) (int, bool) {
	raw, err := os.ReadFile(o.pidPath(b))
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, false
	}
	exe, err := os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	if err != nil || strings.TrimSuffix(exe, " (deleted)") != filepath.Join(o.runDir, b.name) {
		return 0, false
	}
	return pid, true
}

func (o *upOptions) pidPath(b background) string   { return filepath.Join(o.runDir, b.name+".pid") }
func (o *upOptions) logPath(b background) string   { return filepath.Join(o.runDir, b.name+".log") }
func (o *upOptions) stampPath(b background) string { return filepath.Join(o.runDir, b.name+".config") }

// checkRestartNeeded lists processes make up started whose startup config
// changed (or MODE differs) since they started.
func checkRestartNeeded(envPath, nocEnvPath, reportDir, rtutilConfig, runDir string, cfg Config, cfgErr error) checkResult {
	r := checkResult{Name: "Restart needed"}
	o := &upOptions{envPath: envPath, nocEnvPath: nocEnvPath, reportDir: reportDir, runDir: runDir, rtutilConfig: rtutilConfig}
	for _, p := range []*string{&o.envPath, &o.nocEnvPath, &o.reportDir, &o.runDir} {
		if abs, err := filepath.Abs(*p); err == nil {
			*p = abs
		}
	}
	o.nocDir = filepath.Dir(o.nocEnvPath)
	var reasons []string
	for _, b := range o.services(cfg, cfgErr) {
		if reason := o.restartReason(b); reason != "" {
			reasons = append(reasons, b.name+": "+reason)
		}
	}
	if len(reasons) > 0 {
		r.Level, r.Detail, r.Fix = levelWarn, strings.Join(reasons, " · "), "make up (ပြောင်းထားတာကို restart လုပ်ပေးမည်)"
		return r
	}
	r.Level, r.Detail = levelOK, "none"
	return r
}

// nocConfigs are the files noc_automation reads once at startup: its .env
// and the workflow engine config named there (relative to its folder).
func (o *upOptions) nocConfigs() []string {
	files := []string{o.nocEnvPath}
	if env, err := godotenv.Read(o.nocEnvPath); err == nil && env["WORKFLOW_ENGINE_CONFIG_PATH"] != "" {
		p := env["WORKFLOW_ENGINE_CONFIG_PATH"]
		if !filepath.IsAbs(p) {
			p = filepath.Join(o.nocDir, p)
		}
		files = append(files, p)
	}
	return files
}

// restartReason says why a process up started must be restarted, or "".
// The pid file is written when the process starts, so its mtime is the
// start time.
func (o *upOptions) restartReason(b background) string {
	if _, ok := o.livePID(b); !ok {
		return ""
	}
	if b.stamp != "" {
		if running := o.readStamp(b); running != b.stamp {
			was := "default config"
			if running != "" {
				was = filepath.Base(running)
			}
			return "running with " + was + ", MODE wants " + filepath.Base(b.stamp)
		}
	}
	started, err := os.Stat(o.pidPath(b))
	if err != nil {
		return ""
	}
	for _, f := range b.configs {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(started.ModTime()) {
			return fmt.Sprintf("%s changed after start (%s > %s)", filepath.Base(f),
				st.ModTime().Format("01-02 15:04"), started.ModTime().Format("01-02 15:04"))
		}
	}
	return ""
}

func (o *upOptions) readStamp(b background) string {
	raw, _ := os.ReadFile(o.stampPath(b))
	return strings.TrimSpace(string(raw))
}

func (o *upOptions) relLog(b background) string {
	if wd, err := os.Getwd(); err == nil {
		if rel, err := filepath.Rel(wd, o.logPath(b)); err == nil {
			return rel
		}
	}
	return o.logPath(b)
}

// waitFor polls ready every 500ms for up to startWait.
func waitFor(ready func(context.Context) bool) (time.Duration, error) {
	start := time.Now()
	for time.Since(start) < startWait {
		ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
		ok := ready(ctx)
		cancel()
		if ok {
			return time.Since(start).Round(time.Second), nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return 0, errors.New("timeout")
}

func tail(path string, n int) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	lines := bytes.Split(bytes.TrimRight(data, "\n"), []byte("\n"))
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return bytes.Join(lines, []byte("\n"))
}

func indent(b []byte) string {
	s := strings.TrimRight(string(b), "\n")
	return "      " + strings.ReplaceAll(s, "\n", "\n      ")
}

func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	return lines[len(lines)-1]
}

// goWorkEnv is the extra build environment for a service in dir: GOWORK=off
// when the go.work that applies there names a module folder that does not
// exist on this machine. A go.work is laid out for one checkout (rtutil's
// says ../rtdatacore, which here is ../../rtdatacore), and with a missing
// folder go build fails before it starts. With GOWORK=off the build uses the
// versions go.mod pins instead.
func goWorkEnv(dir string) []string {
	cmd := exec.Command("go", "env", "GOWORK")
	cmd.Dir = dir
	out, err := cmd.Output()
	work := strings.TrimSpace(string(out))
	if err != nil || work == "" || work == "off" {
		return nil
	}
	data, err := os.ReadFile(work)
	if err != nil {
		return nil
	}
	for _, use := range goWorkUses(string(data)) {
		if !filepath.IsAbs(use) {
			use = filepath.Join(filepath.Dir(work), use)
		}
		if st, err := os.Stat(use); err != nil || !st.IsDir() {
			return []string{"GOWORK=off"}
		}
	}
	return nil
}

// goWorkUses lists the module folders of a go.work's use directives, in the
// block form "use ( a b )" and the one-line form "use a".
func goWorkUses(data string) []string {
	var uses []string
	inBlock := false
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if i := strings.Index(line, "//"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		switch {
		case inBlock && line == ")":
			inBlock = false
		case inBlock && line != "":
			uses = append(uses, strings.Trim(line, `"`))
		case line == "use (" || line == "use(":
			inBlock = true
		case strings.HasPrefix(line, "use "):
			uses = append(uses, strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "use ")), `"`))
		}
	}
	return uses
}
