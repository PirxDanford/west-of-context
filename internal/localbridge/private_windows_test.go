package localbridge

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"unsafe"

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
	if err := privateACLError(descriptor, user.User.Sid, protected); err != nil {
		t.Fatalf("%s: %v (security descriptor: %s)", path, err, descriptor)
	}
}

func privateACLError(descriptor *windows.SECURITY_DESCRIPTOR, user *windows.SID, protected bool) error {
	control, _, err := descriptor.Control()
	if err != nil {
		return fmt.Errorf("read security descriptor control: %w", err)
	}
	if protected && control&windows.SE_DACL_PROTECTED == 0 {
		return fmt.Errorf("DACL is not protected")
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		return fmt.Errorf("read DACL: %w", err)
	}
	if dacl == nil || dacl.AceCount != 1 {
		return fmt.Errorf("DACL must contain exactly one access entry")
	}
	var ace *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(dacl, 0, &ace); err != nil {
		return fmt.Errorf("read access entry: %w", err)
	}
	if ace.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE ||
		!windows.EqualSid((*windows.SID)(unsafe.Pointer(&ace.SidStart)), user) {
		return fmt.Errorf("DACL does not grant access exclusively to the current user")
	}
	return nil
}

func TestPrivateACLRecognizesSIDAliases(t *testing.T) {
	user, err := windows.StringToSid("S-1-5-18")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name      string
		sddl      string
		protected bool
		wantError bool
	}{
		{"aliased SID", "D:P(A;OICI;FA;;;SY)", true, false},
		{"inherited ACL", "D:(A;ID;FA;;;SY)", false, false},
		{"unprotected ACL", "D:(A;;FA;;;SY)", true, true},
		{"wrong SID", "D:P(A;;FA;;;BA)", true, true},
		{"extra access entry", "D:P(A;;FA;;;SY)(A;;FA;;;BA)", true, true},
		{"denied entry", "D:P(D;;FA;;;SY)", true, true},
		{"null DACL", "D:NO_ACCESS_CONTROL", false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			descriptor, err := windows.SecurityDescriptorFromString(tt.sddl)
			if err != nil {
				t.Fatal(err)
			}
			err = privateACLError(descriptor, user, tt.protected)
			if (err != nil) != tt.wantError {
				t.Fatalf("privateACLError() = %v, want error %v", err, tt.wantError)
			}
		})
	}
}
