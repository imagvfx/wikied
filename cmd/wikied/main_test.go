package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRunDispatch(t *testing.T) {
	cases := []struct {
		args    []string
		wantOut string
		wantErr string
	}{
		{[]string{"help"}, usage + "\n", ""},
		{[]string{"-h"}, usage + "\n", ""},
		{[]string{"--help"}, usage + "\n", ""},
		{nil, "", usage},
		{[]string{"-unknown"}, "", "flag provided but not defined: -unknown"},
		{[]string{"bogus"}, "", `unknown command "bogus"`},
	}
	for _, tc := range cases {
		var out bytes.Buffer
		err := run(tc.args, &out)
		if out.String() != tc.wantOut {
			t.Errorf("run(%v) out = %q, want %q", tc.args, out.String(), tc.wantOut)
		}
		if tc.wantErr == "" {
			if err != nil {
				t.Errorf("run(%v): unexpected err %v", tc.args, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("run(%v): got nil error, want %q", tc.args, tc.wantErr)
			continue
		}
		if !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("run(%v) err = %q, want %q", tc.args, err.Error(), tc.wantErr)
		}
	}
}
