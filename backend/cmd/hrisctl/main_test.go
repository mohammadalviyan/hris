package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{name: "help", args: []string{"--help"}, wantCode: 0, wantStdout: "tenant create"},
		{name: "no args prints usage", args: nil, wantCode: 2, wantStderr: "Usage:"},
		{name: "unknown command", args: []string{"bogus"}, wantCode: 2, wantStderr: `unknown command "bogus"`},
		{name: "tenant help", args: []string{"tenant", "--help"}, wantCode: 0, wantStdout: "--admin-email"},
		{name: "tenant create help", args: []string{"tenant", "create", "--help"}, wantCode: 0, wantStdout: "-slug"},
		{name: "tenant create missing flags", args: []string{"tenant", "create", "--slug", "nusantara"}, wantCode: 2, wantStderr: "missing required flags --name, --admin-email"},
		{
			name:       "tenant create not implemented",
			args:       []string{"tenant", "create", "--slug", "nusantara", "--name", "PT Nusantara Teknologi", "--admin-email", "admin@nusantara.test"},
			wantCode:   1,
			wantStderr: "not implemented yet",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := run(tc.args, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit code = %d, want %d (stderr: %s)", code, tc.wantCode, stderr.String())
			}
			if !strings.Contains(stdout.String(), tc.wantStdout) {
				t.Errorf("stdout = %q, want it to contain %q", stdout.String(), tc.wantStdout)
			}
			if !strings.Contains(stderr.String(), tc.wantStderr) {
				t.Errorf("stderr = %q, want it to contain %q", stderr.String(), tc.wantStderr)
			}
		})
	}
}
