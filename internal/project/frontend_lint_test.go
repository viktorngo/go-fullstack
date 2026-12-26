package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// lintCase is one source file added to web/. rule is the ESLint rule that
// rejects it, or empty when the lint has to pass.
type lintCase struct{ path, code, rule string }

var lintCases = []lintCase{
	{"src/a.ts", `fetch("/v1/items/list")`, "no-restricted-globals"},
	{"src/a.ts", `new XMLHttpRequest()`, "no-restricted-globals"},
	{"src/a.ts", `new WebSocket("/v1/x")`, "no-restricted-globals"},
	{"src/a.ts", `new EventSource("/v1/x")`, "no-restricted-globals"},
	{"src/a.ts", `import axios from "axios"`, "no-restricted-imports"},
	{"src/a.ts", `import("axios")`, "no-restricted-syntax"},
	{"src/a.ts", `require("ky")`, "no-restricted-syntax"},
	{"src/a.ts", `/* eslint-disable */ fetch("/v1/x")`, "no-restricted-globals"},
	{"src/pages/a.ts", `import { client } from "../api/generated/client.gen.js"`, "no-restricted-imports"},
	{"src/pages/a.ts", `import("../api/generated/index.js")`, "no-restricted-syntax"},
	{"src/a.ts", `import { client } from "./api/generated/index.js"`, "no-restricted-imports"},
	{"src/api/a.ts", `import { client } from "./generated/client.gen.js"; fetch("/v1/items/list")`, ""},
	{"src/pages/a.ts", `import { listItems } from "../api/a.js"`, ""},
}

var frameworkLintCases = map[string][]lintCase{
	"frontend-react": {{"src/a.tsx", `const app = <button onClick={() => window.fetch("/v1/x")} />`, "no-restricted-globals"}},
	"frontend-vue":   {{"src/A.vue", `<script setup lang="ts">globalThis.fetch("/v1/x")</script>`, "no-restricted-globals"}},
}

// TestFrontendLint checks that "npm run lint" passes in a new project of each
// framework and rejects network calls outside web/src/api/.
func TestFrontendLint(t *testing.T) {
	if testing.Short() {
		t.Skip("npm needs the network")
	}
	for _, name := range frontendNames {
		t.Run(name, func(t *testing.T) {
			web := filepath.Join(newFrontendSkeleton(t, name), "web")
			runIn(t, web, "npm", "ci", "--no-audit", "--no-fund")
			runIn(t, web, "npm", "run", "lint")
			for _, c := range slices.Concat(lintCases, frameworkLintCases[name]) {
				path := filepath.Join(web, filepath.FromSlash(c.path))
				if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(c.code+"\n"), 0644); err != nil {
					t.Fatal(err)
				}
				cmd := exec.Command("npm", "run", "lint")
				cmd.Dir = web
				output, err := cmd.CombinedOutput()
				switch {
				case c.rule == "" && err != nil:
					t.Errorf("%s %q: lint failed: %v\n%s", c.path, c.code, err, output)
				case c.rule != "" && (err == nil || !strings.Contains(string(output), c.rule)):
					t.Errorf("%s %q: want %s, got: %v\n%s", c.path, c.code, c.rule, err, output)
				}
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

// TestVueESLintConfigMatchesBase keeps the Vue config equal to the shared one
// apart from the parser for .vue files.
func TestVueESLintConfigMatchesBase(t *testing.T) {
	lines := func(name string, hunks []hunk) string {
		content, err := templateFiles.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		kept, err := cutHunks(strings.Split(string(content), "\n"), hunks)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return strings.Join(kept, "\n")
	}
	base := lines(baseDir+"/web/eslint.config.mjs", nil)
	vue := lines(frontendDir+"/vue/eslint.config.mjs", []hunk{
		{first: "import vueParser from 'vue-eslint-parser';"},
		{first: "// Vue files need their own parser, which reads their scripts as TypeScript.", last: "},"},
	})
	if base != vue {
		t.Errorf("the Vue ESLint config differs from the base one:\n--- base\n%s\n--- vue\n%s", base, vue)
	}
}
