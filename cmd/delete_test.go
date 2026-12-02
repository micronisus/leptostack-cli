package cmd

import (
	"strings"
	"testing"

	"github.com/micronisus/leptostack-cli/internal/cli"
	"github.com/micronisus/leptostack-cli/internal/config"
	"github.com/micronisus/leptostack-cli/internal/testutil"
)

const twoClusterConfig = `apiVersion: v1
kind: LeptostackConfig
current-context: local
clusters:
  local:
    provider: minikube
    clusterName: local
  dev:
    provider: minikube
    clusterName: dev
`

// TestDeleteOnlyDeletesCluster guards that `delete` removes the cluster and does
// not recreate it (which would re-run minikube start and the Flux bootstrap).
func TestDeleteOnlyDeletesCluster(t *testing.T) {
	env := newEnv(t)
	testutil.SetHomeConfig(t, testConfig)

	_, errOut, code := runCLI(t, "", "delete", "cluster", "local", "--yes")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr=%s)", code, errOut)
	}
	if !env.HasInvocation(t, "minikube delete -p leptostack-local") {
		t.Fatalf("expected the cluster to be deleted; got %v", env.Invocations(t))
	}
	for _, line := range env.Invocations(t) {
		if strings.Contains(line, "minikube start") {
			t.Fatalf("delete must not recreate the cluster; got %v", env.Invocations(t))
		}
		if strings.Contains(line, "bootstrap") {
			t.Fatalf("delete must not re-bootstrap Flux; got %v", env.Invocations(t))
		}
	}
}

// TestDeleteClusterKeepsConfigByDefault guards that the configuration is only
// removed when --remove-config is passed.
func TestDeleteClusterKeepsConfigByDefault(t *testing.T) {
	newEnv(t)
	path := testutil.SetHomeConfig(t, twoClusterConfig)

	_, errOut, code := runCLI(t, "", "delete", "cluster", "local", "--yes")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr=%s)", code, errOut)
	}
	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Clusters["local"] == nil {
		t.Fatalf("configuration must be kept without --remove-config: %+v", cfg.Clusters)
	}
	if cfg.CurrentContext != "local" {
		t.Fatalf("current-context = %q, want local", cfg.CurrentContext)
	}
}

// TestDeleteClusterRemovesConfigEntry guards that --remove-config removes the
// cluster entry and moves current-context to a remaining cluster.
func TestDeleteClusterRemovesConfigEntry(t *testing.T) {
	newEnv(t)
	path := testutil.SetHomeConfig(t, twoClusterConfig)

	_, errOut, code := runCLI(t, "", "delete", "cluster", "local", "--yes", "--remove-config")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr=%s)", code, errOut)
	}
	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Clusters["local"] != nil {
		t.Fatalf("deleted cluster must be removed from the configuration: %+v", cfg.Clusters)
	}
	if cfg.Clusters["dev"] == nil {
		t.Fatalf("other clusters must be kept: %+v", cfg.Clusters)
	}
	if cfg.CurrentContext != "dev" {
		t.Fatalf("current-context = %q, want the remaining cluster", cfg.CurrentContext)
	}
}

// TestDeleteClusterRemovesLastConfigEntry guards that --remove-config on the only
// cluster leaves a valid configuration with no clusters and no current-context.
func TestDeleteClusterRemovesLastConfigEntry(t *testing.T) {
	newEnv(t)
	path := testutil.SetHomeConfig(t, testConfig)

	_, errOut, code := runCLI(t, "", "delete", "cluster", "local", "--yes", "--remove-config")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr=%s)", code, errOut)
	}
	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Clusters) != 0 {
		t.Fatalf("expected no clusters left, got %+v", cfg.Clusters)
	}
	if cfg.CurrentContext != "" {
		t.Fatalf("current-context = %q, want empty", cfg.CurrentContext)
	}
}

// TestDeleteClusterKeepsConfigOnFailure guards that a failed provider delete
// leaves the configuration untouched even with --remove-config.
func TestDeleteClusterKeepsConfigOnFailure(t *testing.T) {
	env := newEnv(t)
	env.Tool(t, "minikube", "exit 1\n")
	path := testutil.SetHomeConfig(t, testConfig)

	_, _, code := runCLI(t, "", "delete", "cluster", "local", "--yes", "--remove-config")
	if code == 0 {
		t.Fatal("expected a failed delete to return a non-zero exit code")
	}
	cfg, err := config.LoadFrom(path)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if cfg.Clusters["local"] == nil {
		t.Fatal("a failed delete must keep the cluster configuration")
	}
	if cfg.CurrentContext != "local" {
		t.Fatalf("current-context = %q, want local", cfg.CurrentContext)
	}
}

// TestDeleteRequiresSubcommand guards that bare `delete` only prints help and
// does not delete the cluster.
func TestDeleteRequiresSubcommand(t *testing.T) {
	env := newEnv(t)
	testutil.SetHomeConfig(t, testConfig)

	_, errOut, code := runCLI(t, "", "delete")
	if code != 0 {
		t.Fatalf("exit code = %d (stderr=%s)", code, errOut)
	}
	if env.HasInvocation(t, "minikube delete") {
		t.Fatalf("bare delete must not delete the cluster; got %v", env.Invocations(t))
	}
}

// TestDeleteClusterRequiresName guards that `delete cluster` needs an explicit
// cluster name.
func TestDeleteClusterRequiresName(t *testing.T) {
	env := newEnv(t)
	testutil.SetHomeConfig(t, testConfig)

	_, _, code := runCLI(t, "", "delete", "cluster", "--yes")
	if code != cli.ExitUsage {
		t.Fatalf("exit code = %d, want %d", code, cli.ExitUsage)
	}
	if env.HasInvocation(t, "minikube delete") {
		t.Fatalf("missing name must not delete the cluster; got %v", env.Invocations(t))
	}
}

// TestDeleteClusterRejectsClusterFlag guards that -c is not applicable to
// `delete cluster`; the name is positional.
func TestDeleteClusterRejectsClusterFlag(t *testing.T) {
	env := newEnv(t)
	testutil.SetHomeConfig(t, testConfig)

	_, errOut, code := runCLI(t, "", "delete", "cluster", "-c", "local", "--yes")
	if code != cli.ExitUsage {
		t.Fatalf("exit code = %d (stderr=%s), want %d", code, errOut, cli.ExitUsage)
	}
	if env.HasInvocation(t, "minikube delete") {
		t.Fatalf("-c must not delete a cluster; got %v", env.Invocations(t))
	}
}
