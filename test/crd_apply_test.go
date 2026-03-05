// Copyright 2024 Red Hat, Inc.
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

package test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apiextensionsclientset "k8s.io/apiextensions-apiserver/pkg/client/clientset/clientset"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
	"sigs.k8s.io/yaml"
)

// TestCRDsApplyToAPIServer verifies that generated CRDs can be applied to a real API server.
// This catches invalid CRDs (e.g. CEL rule cost exceeds budget, oldSelf in uncorrelatable schema)
// that would otherwise only fail when applied in a real cluster or by downstream consumers.
//
// Requires KUBEBUILDER_ASSETS pointing to envtest binaries for Kubernetes 1.25+ (e.g. 1.29.0).
// CEL cost limits and oldSelf rules are only enforced in 1.25+; with older servers the test may
// pass even when CRDs would be rejected in production. Set ENVTEST_K8S_VERSION=1.29.0 (or higher)
// before running "make test" so that setup-envtest downloads the right server.
func TestCRDsApplyToAPIServer(t *testing.T) {
	env := &envtest.Environment{
		CRDDirectoryPaths:     []string{}, // we apply CRDs ourselves
		ErrorIfCRDPathMissing: false,
	}

	cfg, err := env.Start()
	if err != nil {
		t.Fatalf("envtest start: %v", err)
	}
	defer env.Stop()

	ctx := context.Background()
	client, err := apiextensionsclientset.NewForConfig(cfg)
	if err != nil {
		t.Fatalf("create apiextensions client: %v", err)
	}

	crdDir := filepath.Join("..", "config", "crd", "bases")
	if _, err := os.Stat(crdDir); os.IsNotExist(err) {
		// When run from repo root (e.g. make test), cwd is repo root
		crdDir = "config/crd/bases"
	}
	if _, err := os.Stat(crdDir); os.IsNotExist(err) {
		t.Skipf("CRD directory %s not found (run from repo root after 'make manifests')", crdDir)
	}

	entries, err := os.ReadDir(crdDir)
	if err != nil {
		t.Fatalf("read CRD dir: %v", err)
	}

	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".yaml" {
			continue
		}
		path := filepath.Join(crdDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("read %s: %v", path, err)
			continue
		}
		var crd apiextensionsv1.CustomResourceDefinition
		if err := yaml.Unmarshal(data, &crd); err != nil {
			t.Errorf("unmarshal %s: %v", path, err)
			continue
		}
		if crd.Kind != "CustomResourceDefinition" || crd.APIVersion != "apiextensions.k8s.io/v1" {
			continue
		}
		_, err = client.ApiextensionsV1().CustomResourceDefinitions().Create(ctx, &crd, metav1.CreateOptions{})
		if err != nil {
			t.Errorf("apply CRD %s: %v", crd.Name, err)
		}
	}
}
