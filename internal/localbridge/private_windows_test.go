package localbridge

import (
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestPrivateBridgeDirectoryRestrictsAccessToCurrentUser(t *testing.T) {
	directory, err := createPrivateDirectory()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(directory)
	endpoint := filepath.Join(directory, "mcp")
	listener, err := net.Listen("unix", endpoint)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	defer os.Remove(endpoint)
	checkPrivateACL(t, directory, true)
	checkPrivateACL(t, endpoint, false)
}

func checkPrivateACL(t *testing.T, path string, protected bool) {
	t.Helper()
	descriptor, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	dacl := descriptor.String()
	if (protected && !strings.HasPrefix(dacl, "D:P")) || strings.Count(dacl, "(A;") != 1 || !strings.Contains(dacl, user.User.Sid.String()) {
		t.Fatal("bridge object is not restricted to the current user")
	}
}
