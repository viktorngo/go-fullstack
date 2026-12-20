package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
)

const oauth2TestFile = "internal/server/oauth2_test.go"

func existingOAuth2(root *os.Root, names []string) ([]byte, bool, error) {
	if !slices.ContainsFunc(names, isAPIComponent) {
		return nil, false, nil
	}
	source, err := root.ReadFile(oauth2ServerFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	bundled := bytes.Contains(source, []byte(`"github.com/MicahParks/keyfunc/v3"`)) &&
		bytes.Contains(source, []byte("func NewOAuth2Authorizer("))
	return source, bundled, err
}

func installOAuth2(root *os.Root, files map[string][]byte, installed []string, current []byte, bundled bool) ([]rewrite, error) {
	var updates []rewrite
	if current != nil {
		disabled, err := readBase(oauth2DisabledSource)
		if err != nil {
			return nil, err
		}
		switch {
		case bundled:
			// OAuth2 was bundled in older API scaffolds. Keep their local implementation and tests.
			if _, err := root.Lstat(oauth2TestFile); err == nil {
				delete(files, oauth2TestFile)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return nil, err
			}
		case bytes.Equal(current, disabled):
			updates = append(updates, rewrite{oauth2ServerFile, current, files[oauth2ServerFile]})
		default:
			return nil, fmt.Errorf("cannot install oauth2 over customized %s", oauth2ServerFile)
		}
		delete(files, oauth2ServerFile)
	}
	for _, mode := range installed {
		if !isAPIComponent(mode) {
			continue
		}
		if err := requireOAuth2Hooks(root, mode); err != nil {
			return nil, err
		}
	}
	return updates, nil
}

// requireOAuth2Hooks checks that the mode's Wire injector already provides
// the OAuth2 authorizer, as every injector this CLI renders does. A project
// generated before OAuth2 was bundled into the API scaffolds (a Todo-era
// project) lacks it; the CLI no longer patches those, so it refuses instead of
// writing an injector that does not match the project's services.
func requireOAuth2Hooks(root *os.Root, mode string) error {
	dir := "cmd/server/components/" + mode + "/"
	for name, marker := range map[string]string{
		dir + "wire.go":     "server.NewOAuth2Authorizer,",
		dir + "wire_gen.go": "server.NewOAuth2Authorizer()",
	} {
		source, err := root.ReadFile(name)
		if err != nil {
			return err
		}
		if !bytes.Contains(source, []byte(marker)) {
			return fmt.Errorf("cannot install oauth2: %s does not provide server.NewOAuth2Authorizer; projects generated before OAuth2 was bundled are no longer supported, so regenerate the project with go-fullstack new and move your code into it", name)
		}
	}
	return nil
}
