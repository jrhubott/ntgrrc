package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/corbym/gocrest/is"
	"github.com/corbym/gocrest/then"
)

func writePasswordFile(t *testing.T, content string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "passwords")
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	return path
}

const passwordFileContent = `# switch passwords
192.168.0.22 = secret 22
switch-patio.home=pass=with=equals

*=fallback
`

func TestLookupPasswordForHost(t *testing.T) {
	path := writePasswordFile(t, passwordFileContent, 0600)

	pwd, found, err := lookupPassword(path, "192.168.0.22")
	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, found, is.True())
	then.AssertThat(t, pwd, is.EqualTo("secret 22"))

	pwd, _, _ = lookupPassword(path, "switch-patio.home")
	then.AssertThat(t, pwd, is.EqualTo("pass=with=equals"))
}

func TestLookupPasswordFallsBackToWildcard(t *testing.T) {
	path := writePasswordFile(t, passwordFileContent, 0600)

	pwd, found, err := lookupPassword(path, "192.168.0.99")

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, found, is.True())
	then.AssertThat(t, pwd, is.EqualTo("fallback"))
}

func TestLookupPasswordNoMatch(t *testing.T) {
	path := writePasswordFile(t, "192.168.0.22=x\n", 0600)

	_, found, err := lookupPassword(path, "192.168.0.23")

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, found, is.False())
}

func TestLookupPasswordMissingFileIsNotAnError(t *testing.T) {
	_, found, err := lookupPassword(filepath.Join(t.TempDir(), "nope"), "192.168.0.22")

	then.AssertThat(t, err, is.Nil())
	then.AssertThat(t, found, is.False())
}

func TestLookupPasswordRejectsFileReadableByOthers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix file permissions only")
	}
	path := writePasswordFile(t, "192.168.0.22=x\n", 0644)

	_, _, err := lookupPassword(path, "192.168.0.22")

	then.AssertThat(t, err, is.Not(is.Nil()))
}

func TestLookupPasswordRejectsMalformedLine(t *testing.T) {
	path := writePasswordFile(t, "192.168.0.22 secret\n", 0600)

	_, _, err := lookupPassword(path, "192.168.0.22")

	then.AssertThat(t, err, is.Not(is.Nil()))
}
