// Copyright 2026 The Kubeswitch authors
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

package switcher

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestInitializeKubeconfigSources(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("AppData", home)
	envPath := filepath.Join(home, "from-env")
	t.Setenv("KUBECONFIG", envPath)
	defaultPath := filepath.Join(home, ".kube", "config")
	configFile := filepath.Join(home, "switch-config.yaml")
	writeFixture := func(t *testing.T, path, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	configHome, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, defaultPath, "")
	writeFixture(t, envPath, "")
	writeFixture(t, filepath.Join(configHome, "doctl", "config.yaml"), "")

	savedConfigPath, savedKubeconfigPath, savedStateDirectory := configPath, kubeconfigPath, stateDirectory
	savedShowDebugLogs, savedNoIndex := showDebugLogs, noIndex
	t.Cleanup(func() {
		configPath, kubeconfigPath, stateDirectory = savedConfigPath, savedKubeconfigPath, savedStateDirectory
		showDebugLogs, noIndex = savedShowDebugLogs, savedNoIndex
	})
	configPath = configFile
	const filesystemStore = "kubeconfigStores:\n- kind: filesystem\n  paths: [explicit]\n"
	const digitalOceanStore = "- kind: digitalocean\n  id: explicit-do\n"
	for _, tc := range []struct {
		name, config, flag    string
		withConfig            bool
		wantPaths, wantStores []string
		wantError             string
	}{
		{
			name:       "automatic sources without a switch config",
			wantPaths:  []string{defaultPath, envPath},
			wantStores: []string{"filesystem.env-and-flag", "digitalocean.doDefaultStore"},
		},
		{
			name: "explicit flag replaces the default path without a switch config", flag: "~/other",
			wantPaths:  []string{filepath.Join(home, "other"), envPath},
			wantStores: []string{"filesystem.env-and-flag", "digitalocean.doDefaultStore"},
		},
		{
			name: "only configured stores", withConfig: true, config: filesystemStore + digitalOceanStore,
			wantPaths: []string{"explicit"}, wantStores: []string{"filesystem.default", "digitalocean.explicit-do"},
		},
		{
			name: "explicit flag adds the default path to configured stores", withConfig: true, config: filesystemStore,
			flag: "~/.kube/config", wantPaths: []string{"explicit", defaultPath},
			wantStores: []string{"filesystem.default", "filesystem.env-and-flag"},
		},
		{
			name: "switch config without stores still accepts an explicit path", withConfig: true,
			flag: "~/.kube/config", wantPaths: []string{defaultPath}, wantStores: []string{"filesystem.env-and-flag"},
		},
		{
			name: "switch config without explicit sources", withConfig: true,
			wantError: "configure a kubeconfig store or set --kubeconfig-path",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.withConfig {
				writeFixture(t, configFile, "kind: SwitchConfig\nversion: v1alpha1\n"+tc.config)
				t.Cleanup(func() {
					if err := os.Remove(configFile); err != nil {
						t.Error(err)
					}
				})
			}
			cmd := &cobra.Command{}
			setCommonFlags(cmd)
			if tc.flag != "" {
				if err := cmd.ParseFlags([]string{"--kubeconfig-path", tc.flag}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.flag == "" && getKubeconfigPathFromFlag() != defaultPath {
				t.Fatal("commands using the active kubeconfig should still fall back to the default path")
			}

			stores, config, err := initialize()
			if tc.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantError) {
					t.Fatalf("initialize() error = %v, want %q", err, tc.wantError)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			var ids, paths []string
			for _, store := range stores {
				ids = append(ids, store.GetID())
			}
			for _, store := range config.KubeconfigStores {
				paths = append(paths, store.Paths...)
			}
			if !slices.Equal(ids, tc.wantStores) || !slices.Equal(paths, tc.wantPaths) {
				t.Fatalf("stores = %v, paths = %v; want stores = %v, paths = %v", ids, paths, tc.wantStores, tc.wantPaths)
			}
		})
	}
}
