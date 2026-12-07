// Copyright 2026 The Kubeswitch authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package store

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	storetypes "github.com/danielfoehrkn/kubeswitch/pkg/store/types"
	"github.com/danielfoehrkn/kubeswitch/types"
)

func TestFilesystemSearchSkipsDanglingSymlinks(t *testing.T) {
	for _, linkName := range []string{"AGENTS.md", "config"} {
		t.Run(linkName, func(t *testing.T) {
			root, target := t.TempDir(), t.TempDir()
			if err := os.WriteFile(filepath.Join(target, "config"), nil, 0600); err != nil {
				t.Fatal(err)
			}
			brokenDir := filepath.Join(root, "broken")
			if err := os.Mkdir(brokenDir, 0700); err != nil {
				t.Fatal(err)
			}
			fileLinkDir := filepath.Join(root, "file-link")
			if err := os.Mkdir(fileLinkDir, 0700); err != nil {
				t.Fatal(err)
			}
			symlink := func(target, link string) {
				t.Helper()
				if err := os.Symlink(target, link); err != nil {
					if runtime.GOOS == "windows" && os.IsPermission(err) {
						t.Skipf("symlink creation not permitted: %v", err)
					}
					t.Fatal(err)
				}
			}
			symlink("missing", filepath.Join(brokenDir, linkName))
			symlink(target, filepath.Join(root, "dir-link"))
			fileLink := filepath.Join(fileLinkDir, "config")
			symlink(filepath.Join(target, "config"), fileLink)

			store, err := NewFilesystemStore("config", types.KubeconfigStore{Paths: []string{root}})
			if err != nil {
				t.Fatal(err)
			}
			if err := store.VerifyKubeconfigPaths(); err != nil {
				t.Fatal(err)
			}
			results := make(chan storetypes.SearchResult)
			go func() {
				defer close(results)
				store.StartSearch(results)
			}()
			var paths []string
			for result := range results {
				if result.Error != nil {
					t.Errorf("unexpected search error: %v", result.Error)
					continue
				}
				paths = append(paths, result.KubeconfigPath)
			}
			want := []string{filepath.Join(root, "dir-link", "config"), fileLink}
			if !slices.Equal(paths, want) {
				t.Errorf("search returned %v, want %v", paths, want)
			}
		})
	}
}
