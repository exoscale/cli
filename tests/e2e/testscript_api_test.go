//go:build api || local_integration

package e2e_test

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rogpeppe/go-internal/testscript"
)

// APITestSuite holds per-run metadata shared across all scenarios.
// Each scenario manages the lifecycle of its own resources.
type APITestSuite struct {
	Zone  string
	RunID string
}

// TestScriptsAPIStorage runs API e2e scenarios under scenarios/with-api/storage/.
// Run with: go test -v -tags=api -timeout 10m -run TestScriptsAPIStorage
func TestScriptsAPIStorage(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/storage")
}

// TestScriptsAPICompute runs API e2e scenarios under scenarios/with-api/compute/.
// Run with: go test -v -tags=api -timeout 30m -run TestScriptsAPICompute
func TestScriptsAPICompute(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/compute")
}

// TestScriptsAPIDBaaS runs API e2e scenarios under scenarios/with-api/dbaas/.
// Run with: go test -v -tags=api -timeout 30m -run TestScriptsAPIDBaaS
func TestScriptsAPIDBaaS(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/dbaas")
}

// TestScriptsAPIDNS runs API e2e scenarios under scenarios/with-api/dns/.
// Run with: go test -v -tags=api -timeout 10m -run TestScriptsAPIDNS
func TestScriptsAPIDNS(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/dns")
}

// TestScriptsAPIAIService runs API e2e scenarios under scenarios/with-api/aiservices/.
// Run with: go test -v -tags=api -timeout 10m -run TestScriptsAPIAIService
func TestScriptsAPIAIService(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/aiservices")
}

// TestScriptsAPIKMS runs API e2e scenarios under scenarios/with-api/kms/.
// Key store scenarios need a reachable XKS proxy, see conditionEnv.
// Run with: go test -v -tags=api -timeout 10m -run TestScriptsAPIKMS
func TestScriptsAPIKMS(t *testing.T) {
	runAPITestSuite(t, "scenarios/with-api/kms")
}

// conditionEnv lists the variables each scenario condition needs. Scenarios
// guarded by a condition are skipped unless all its variables are set.
var conditionEnv = map[string][]string{
	// A customer-managed XKS proxy
	"xks": {"XKS_PROXY_ENDPOINT", "XKS_PROXY_ACCESS_KEY", "XKS_PROXY_SECRET_KEY"},
	// A GPU instance type available in the test zone and a MIG profile valid for it
	"gpu": {"TEST_GPU_INSTANCE_TYPE", "TEST_GPU_MIG_PROFILE"},
}

// runAPITestSuite is the shared runner for per-suite API test functions.
// dir is the directory of .txtar scenarios to run (relative to the e2e package).
//
// Required environment variables:
//
//	EXOSCALE_API_KEY    - Exoscale API key
//	EXOSCALE_API_SECRET - Exoscale API secret
//	EXOSCALE_ZONE       - Zone to run tests in (default: ch-gva-2)
func runAPITestSuite(t *testing.T, dir string) {
	t.Helper()
	if os.Getenv("EXOSCALE_API_KEY") == "" || os.Getenv("EXOSCALE_API_SECRET") == "" {
		t.Skip("Skipping API tests: EXOSCALE_API_KEY and EXOSCALE_API_SECRET must be set")
	}

	zone := os.Getenv("EXOSCALE_ZONE")
	if zone == "" {
		zone = "ch-gva-2"
	}

	// Prefix shared-test-org resources with cli-e2e-<sha>- so a leaked
	// resource maps back to the commit that created it.
	runID := fmt.Sprintf("cli-e2e-%s-%d-%s", shortSHA(), time.Now().Unix(), randString(6))
	t.Logf("API test run ID: %s (zone: %s)", runID, zone)

	suite := &APITestSuite{
		Zone:  zone,
		RunID: runID,
	}

	files, err := findTestScripts(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Logf("No API test scenarios found in %s/", dir)
		return
	}

	testscript.Run(t, testscript.Params{
		Files: files,
		Cmds: map[string]func(ts *testscript.TestScript, neg bool, args []string){
			"execpty":             cmdExecPTY,
			"defer":               cmdDefer,
			"json-setenv":         cmdJSONSetenv,
			"json-setenv-match":   cmdJSONSetenvMatch,
			"wait-instance-state": cmdWaitInstanceState,
			"wait-dbaas-state":    cmdWaitDBAASState,
			"wait-dbaas-backup":   cmdWaitDBAASBackup,
			"sos-multipart":       cmdSOSMultipart,
		},
		Setup: func(e *testscript.Env) error {
			return setupAPITestEnv(e, suite)
		},
		Condition: func(cond string) (bool, error) {
			vars, ok := conditionEnv[cond]
			if !ok {
				return false, fmt.Errorf("unknown condition %q", cond)
			}
			for _, k := range vars {
				if os.Getenv(k) == "" {
					return false, nil
				}
			}
			return true, nil
		},
	})
}

// setupAPITestEnv configures the testscript environment with API credentials
// and run metadata. Each scenario creates and deletes its own resources.
// Credentials are passed via env vars (EXOSCALE_API_KEY / EXOSCALE_API_SECRET)
// so the CLI can run during API tests without writing secrets to disk.
func setupAPITestEnv(e *testscript.Env, suite *APITestSuite) error {
	// Isolate HOME so no real config file is accidentally read.
	e.Setenv("XDG_CONFIG_HOME", e.WorkDir+"/.config")
	e.Setenv("HOME", e.WorkDir)

	// API credentials — the CLI reads these directly, allowing tests to run
	// without a config file.
	e.Setenv("EXOSCALE_API_KEY", os.Getenv("EXOSCALE_API_KEY"))
	e.Setenv("EXOSCALE_API_SECRET", os.Getenv("EXOSCALE_API_SECRET"))

	// Optional endpoint override (local_integration against preprod). No-op
	// for CI: the variable is unset, so the CLI uses the production default.
	if endpoint := os.Getenv("EXOSCALE_API_ENDPOINT"); endpoint != "" {
		e.Setenv("EXOSCALE_API_ENDPOINT", endpoint)
	}

	// Optional settings for the scenarios guarded by a condition.
	for _, vars := range conditionEnv {
		for _, k := range vars {
			if v := os.Getenv(k); v != "" {
				e.Setenv(k, v)
			}
		}
	}

	// Expose the scenario's testing.TB to custom commands.
	tb, ok := e.T().(testing.TB)
	if !ok {
		return fmt.Errorf("unexpected type %T from Env.T", e.T())
	}
	e.Values[tbKey{}] = tb

	// Zone and run metadata
	e.Setenv("EXO_ZONE", suite.Zone)
	e.Setenv("EXO_OUTPUT", "json")
	e.Setenv("TEST_RUN_ID", suite.RunID)
	e.Setenv("TEST_ZONE", suite.Zone)

	return nil
}

// tbKey is the Params.Values key under which Setup stores the testing.TB
// for the current scenario. testscript.TestScript has no error-level logging,
// so deferred cleanup commands report failures through it instead.
type tbKey struct{}

// cmdDefer implements a testscript custom command that follows the behavior
// of Go's own defer statement:
//
//	defer COMMAND [ARGS...]
//
// COMMAND runs when the scenario ends, whether it passed or failed. Deferred
// commands run in reverse registration order, so placing each delete right
// after its create tears resources down in a safe order. A failing deferred
// command is reported as a test error on the scenario, failing the scenario
// even if every script command succeeded.
func cmdDefer(ts *testscript.TestScript, neg bool, args []string) {
	if neg || len(args) == 0 {
		ts.Fatalf("usage: defer COMMAND [ARGS...]")
	}
	tb := ts.Value(tbKey{}).(testing.TB)
	ts.Defer(func() {
		if err := ts.Exec(args[0], args[1:]...); err != nil {
			tb.Errorf("deferred command %v failed: %v", args, err)
		}
	})
}

// cmdJSONSetenv is a testscript custom command:
//
//	json-setenv VARNAME FIELD FILE
//
// Reads FILE (relative to WorkDir), parses it as JSON, and sets the env var
// VARNAME to the string value of top-level FIELD. If the JSON is an array,
// the first element is used.
//
// Typical use after capturing exec output:
//
//	exec exo --output-format json compute instance create ... > out.json
//	json-setenv INSTANCE_ID id out.json
func cmdJSONSetenv(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) != 3 {
		ts.Fatalf("usage: json-setenv VARNAME FIELD FILE")
	}
	varName, field, file := args[0], args[1], args[2]
	content := ts.ReadFile(file)
	val, err := parseJSONField(content, field)
	if err != nil {
		ts.Fatalf("json-setenv: %v", err)
	}
	ts.Setenv(varName, val)
}

// cmdJSONSetenvMatch is a testscript custom command:
//
//	json-setenv-match VARNAME FIELD KEY=VALUE [KEY=VALUE...] FILE
//
// Reads FILE (relative to WorkDir), parses it as a JSON array of objects, and
// sets the env var VARNAME to the string value of FIELD in the first element
// whose KEY fields all equal the given VALUEs.
//
// Typical use to pick one entry out of a list:
//
//	exec exo --output-format json dbaas acl list svc
//	json-setenv-match ACL_ID id username=bob permission=read stdout
func cmdJSONSetenvMatch(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) < 4 {
		ts.Fatalf("usage: json-setenv-match VARNAME FIELD KEY=VALUE [KEY=VALUE...] FILE")
	}
	varName, field, file := args[0], args[1], args[len(args)-1]
	want := map[string]string{}
	for _, kv := range args[2 : len(args)-1] {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			ts.Fatalf("json-setenv-match: invalid KEY=VALUE %q", kv)
		}
		want[k] = v
	}

	var arr []map[string]interface{}
	if err := json.Unmarshal([]byte(ts.ReadFile(file)), &arr); err != nil {
		ts.Fatalf("json-setenv-match: failed to parse JSON array: %v", err)
	}
	for _, obj := range arr {
		matched := true
		for k, v := range want {
			if fmt.Sprintf("%v", obj[k]) != v {
				matched = false
				break
			}
		}
		if !matched {
			continue
		}
		val, ok := obj[field]
		if !ok {
			ts.Fatalf("json-setenv-match: field %q not found in matching element", field)
		}
		ts.Setenv(varName, fmt.Sprintf("%v", val))
		return
	}
	ts.Fatalf("json-setenv-match: no element matches %v", want)
}

// cmdWaitInstanceState is a testscript custom command:
//
//	wait-instance-state ZONE INSTANCE_ID TARGET_STATE [TIMEOUT_SECONDS]
//
// Polls `exo compute instance show` until the instance reaches TARGET_STATE
// or the timeout elapses (default: 300 seconds). Fails the test on timeout.
func cmdWaitInstanceState(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) < 3 || len(args) > 4 {
		ts.Fatalf("usage: wait-instance-state ZONE INSTANCE_ID TARGET_STATE [TIMEOUT_SECONDS]")
	}
	zone, instanceID, targetState := args[0], args[1], args[2]
	timeout := 300 * time.Second
	if len(args) == 4 {
		var secs int
		if _, err := fmt.Sscan(args[3], &secs); err != nil {
			ts.Fatalf("wait-instance-state: invalid timeout %q: %v", args[3], err)
		}
		timeout = time.Duration(secs) * time.Second
	}

	// Propagate the testscript-isolated environment so the poll command uses the
	// same config directory and credentials as the rest of the scenario, not the
	// real process environment.
	// We filter the real env first: on Linux getenv() returns the first match,
	// so simply appending overrides to os.Environ() would have no effect.
	pollEnv := scriptPollEnv(ts)

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := runCLIWithEnv(pollEnv,
			"--zone", zone,
			"--output-format", "json",
			"compute", "instance", "show",
			instanceID,
		)
		if err != nil {
			ts.Logf("wait-instance-state: poll error (will retry): %v", err)
			time.Sleep(10 * time.Second)
			continue
		}
		state, err := parseJSONField(out, "state")
		if err != nil {
			time.Sleep(10 * time.Second)
			continue
		}
		ts.Logf("wait-instance-state: %s → %s (want: %s)", instanceID, state, targetState)
		if state == targetState {
			return
		}
		time.Sleep(10 * time.Second)
	}
	ts.Fatalf("wait-instance-state: timed out waiting for instance %s to reach state %q", instanceID, targetState)
}

// cmdWaitDBAASState is a testscript custom command:
//
//	wait-dbaas-state ZONE SERVICE_NAME TARGET_STATE [TIMEOUT_SECONDS]
//
// Polls `exo dbaas show` until the service reaches TARGET_STATE
// or the timeout elapses (default: 600 seconds). Fails the test on timeout.
// DBaaS provisioning is slower than compute instances, hence the longer default.
func cmdWaitDBAASState(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) < 3 || len(args) > 4 {
		ts.Fatalf("usage: wait-dbaas-state ZONE SERVICE_NAME TARGET_STATE [TIMEOUT_SECONDS]")
	}
	zone, serviceName, targetState := args[0], args[1], args[2]
	timeout := 600 * time.Second
	if len(args) == 4 {
		var secs int
		if _, err := fmt.Sscan(args[3], &secs); err != nil {
			ts.Fatalf("wait-dbaas-state: invalid timeout %q: %v", args[3], err)
		}
		timeout = time.Duration(secs) * time.Second
	}

	pollEnv := scriptPollEnv(ts)

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := runCLIWithEnv(pollEnv,
			"--zone", zone,
			"--output-format", "json",
			"dbaas", "show",
			serviceName,
		)
		if err != nil {
			ts.Logf("wait-dbaas-state: poll error (will retry): %v", err)
			time.Sleep(15 * time.Second)
			continue
		}
		state, err := parseJSONField(out, "state")
		if err != nil {
			time.Sleep(15 * time.Second)
			continue
		}
		ts.Logf("wait-dbaas-state: %s → %s (want: %s)", serviceName, state, targetState)
		if state == targetState {
			return
		}
		time.Sleep(15 * time.Second)
	}
	ts.Fatalf("wait-dbaas-state: timed out waiting for service %s to reach state %q", serviceName, targetState)
}

// cmdWaitDBAASBackup is a testscript custom command:
//
//	wait-dbaas-backup ZONE SERVICE_NAME [TIMEOUT_SECONDS]
//
// Polls `exo dbaas show --backups` until the service has at least one backup
// or the timeout elapses (default: 900 seconds). Fails the test on timeout.
// A service reaches "running" before its first backup exists, and some
// operations (e.g. creating a read replica) are refused until then.
func cmdWaitDBAASBackup(ts *testscript.TestScript, neg bool, args []string) {
	if len(args) < 2 || len(args) > 3 {
		ts.Fatalf("usage: wait-dbaas-backup ZONE SERVICE_NAME [TIMEOUT_SECONDS]")
	}
	zone, serviceName := args[0], args[1]
	timeout := 900 * time.Second
	if len(args) == 3 {
		var secs int
		if _, err := fmt.Sscan(args[2], &secs); err != nil {
			ts.Fatalf("wait-dbaas-backup: invalid timeout %q: %v", args[2], err)
		}
		timeout = time.Duration(secs) * time.Second
	}

	pollEnv := scriptPollEnv(ts)

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		out, err := runCLIWithEnv(pollEnv,
			"--zone", zone,
			"--output-format", "json",
			"dbaas", "show", "--backups",
			serviceName,
		)
		if err != nil {
			ts.Logf("wait-dbaas-backup: poll error (will retry): %v", err)
			time.Sleep(15 * time.Second)
			continue
		}
		var backups []json.RawMessage
		if err := json.Unmarshal([]byte(out), &backups); err != nil {
			ts.Logf("wait-dbaas-backup: unexpected output (will retry): %v", err)
			time.Sleep(15 * time.Second)
			continue
		}
		ts.Logf("wait-dbaas-backup: %s → %d backup(s)", serviceName, len(backups))
		if len(backups) > 0 {
			return
		}
		time.Sleep(15 * time.Second)
	}
	ts.Fatalf("wait-dbaas-backup: timed out waiting for a backup of service %s", serviceName)
}

// scriptPollEnv returns the process environment with the script's HOME,
// XDG_CONFIG_HOME and API credentials, for polling commands that run the CLI
// outside of testscript's exec.
func scriptPollEnv(ts *testscript.TestScript) []string {
	overrides := map[string]string{
		"HOME":                ts.Getenv("HOME"),
		"XDG_CONFIG_HOME":     ts.Getenv("XDG_CONFIG_HOME"),
		"EXOSCALE_API_KEY":    ts.Getenv("EXOSCALE_API_KEY"),
		"EXOSCALE_API_SECRET": ts.Getenv("EXOSCALE_API_SECRET"),
	}
	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		key := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			key = kv[:i]
		}
		if _, overridden := overrides[key]; !overridden {
			env = append(env, kv)
		}
	}
	for k, v := range overrides {
		env = append(env, k+"="+v)
	}
	return env
}

// runCLI runs the exo binary with the given arguments and returns combined stdout+stderr.
func runCLI(args ...string) (string, error) {
	return runCLIWithEnv(nil, args...)
}

// runCLIWithEnv runs the exo binary with an explicit environment (nil inherits the process env).
func runCLIWithEnv(env []string, args ...string) (string, error) {
	cmd := exec.Command(exoBinary, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// parseJSONField extracts a top-level string field from a JSON object.
func parseJSONField(jsonStr, field string) (string, error) {
	// Handle JSON arrays by taking the first element
	trimmed := strings.TrimSpace(jsonStr)
	if strings.HasPrefix(trimmed, "[") {
		var arr []json.RawMessage
		if err := json.Unmarshal([]byte(trimmed), &arr); err != nil {
			return "", err
		}
		if len(arr) == 0 {
			return "", fmt.Errorf("empty JSON array")
		}
		trimmed = string(arr[0])
	}

	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return "", fmt.Errorf("failed to parse JSON: %w", err)
	}
	val, ok := obj[field]
	if !ok {
		return "", fmt.Errorf("field %q not found in JSON", field)
	}
	return fmt.Sprintf("%v", val), nil
}

func randString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	r := rand.New(rand.NewSource(time.Now().UnixNano()))
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[r.Intn(len(letters))]
	}
	return string(b)
}

// shortSHA returns the short commit SHA of the CLI repo, or "unknown" if
// git is unavailable, so the prefix stays well-formed.
func shortSHA() string {
	dir, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			cmd := exec.Command("git", "-C", dir, "rev-parse", "--short", "HEAD")
			out, err := cmd.Output()
			if err != nil {
				return "unknown"
			}
			return strings.TrimSpace(string(out))
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "unknown"
		}
		dir = parent
	}
}
