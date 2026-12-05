package config

import "testing"

func TestPort(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  string
		want string
	}{
		{name: "default", env: "", want: ":9000"},
		{name: "configured port", env: ":8000", want: ":8000"},
		{name: "configured host and port", env: "127.0.0.1:8000", want: "127.0.0.1:8000"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PROTOHACKER_PORT", tt.env)
			if got := Port(); got != tt.want {
				t.Errorf("Port() = %q, want %q", got, tt.want)
			}
		})
	}
}
