package main

import (
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want cliOptions
	}{
		{"none", nil, cliOptions{}},
		{"short verbose", []string{"-v"}, cliOptions{verbose: 1}},
		{"double verbose", []string{"-vv"}, cliOptions{verbose: 2}},
		{"triple verbose", []string{"-vvv"}, cliOptions{verbose: 3}},
		{"long verbose", []string{"--verbose"}, cliOptions{verbose: 1}},
		{"long verbose twice", []string{"--verbose", "--verbose"}, cliOptions{verbose: 2}},
		{"verbose value", []string{"--verbose=3"}, cliOptions{verbose: 3}},
		{"mixed verbose", []string{"-v", "-vv"}, cliOptions{verbose: 3}},
		{"threads", []string{"-t"}, cliOptions{threads: 1}},
		{"threads long", []string{"--threads"}, cliOptions{threads: 1}},
		{"threads value", []string{"--threads=2"}, cliOptions{threads: 2}},
		{"config short", []string{"-c", "other.yaml"}, cliOptions{configPath: "other.yaml"}},
		{"config long", []string{"--config", "other.yaml"}, cliOptions{configPath: "other.yaml"}},
		{"config equals", []string{"--config=other.yaml"}, cliOptions{configPath: "other.yaml"}},
		{"version", []string{"--version"}, cliOptions{showVersion: true}},
		{"help", []string{"--help"}, cliOptions{showHelp: true}},
		{"help short", []string{"-h"}, cliOptions{showHelp: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseArgs(tc.args)
			if err != nil {
				t.Fatalf("parseArgs(%v): %v", tc.args, err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("parseArgs(%v) = %+v, want %+v", tc.args, got, tc.want)
			}
		})
	}
}

func TestParseArgsErrors(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown long", []string{"--bad"}, "No such option: --bad"},
		{"unknown short", []string{"-x"}, "No such option: -x"},
		{"positional", []string{"extra"}, "No such option: extra"},
		{"missing config value", []string{"-c"}, "requires an argument"},
		{"bad verbose value", []string{"--verbose=x"}, "not a valid integer"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := parseArgs(tc.args)
			if err == nil {
				t.Fatalf("parseArgs(%v) succeeded, want error", tc.args)
			}
			if !contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tc.want)
			}
		})
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
