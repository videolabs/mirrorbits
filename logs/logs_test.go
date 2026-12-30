// Copyright (c) 2014-2019 Ludovic Fauvet
// Licensed under the MIT license

package logs

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	. "github.com/etix/mirrorbits/config"
	"github.com/etix/mirrorbits/core"
	"github.com/etix/mirrorbits/filesystem"
	"github.com/etix/mirrorbits/mirrors"
	"github.com/etix/mirrorbits/network"
	"github.com/op/go-logging"
)

type CloseTester struct {
	closed bool
}

func (c *CloseTester) Write(p []byte) (n int, err error) {
	return 0, err
}

func (c *CloseTester) Close() error {
	c.closed = true
	return nil
}

func TestDownloadsLogger_Close(t *testing.T) {
	f := &CloseTester{}

	dlogger.f = f

	if f.closed == true {
		t.Fatalf("Precondition failed")
	}

	dlogger.Close()

	if f.closed == false {
		t.Fatalf("Should be closed")
	}

	if dlogger.l != nil || dlogger.f != nil {
		t.Fatalf("Should be nil")
	}
}

func TestIsTerminal(t *testing.T) {
	stat, _ := os.Stdout.Stat()
	if (stat.Mode() & os.ModeCharDevice) == 0 {
		t.Skip("Cannot test without a valid terminal")
	}

	if !isTerminal(os.Stdout) {
		t.Fatalf("The current terminal is supposed to support colors")
	}

	f, err := os.CreateTemp("", "mirrorbits-tests")
	if err != nil {
		t.Errorf("Unable to create a temporary file: %s", err.Error())
		return
	}
	defer os.Remove(f.Name())

	if isTerminal(f) {
		t.Fatalf("The given file cannot be a terminal")
	}
}

func TestReloadRuntimeLogs(t *testing.T) {
	rlogger.f = nil

	ReloadRuntimeLogs()

	if rlogger.f == nil {
		t.Fatalf("The logger output must be setup")
	}
	if rlogger.f != os.Stderr {
		t.Fatalf("The logger output is expected to be Stderr")
	}
	if logging.GetLevel("main") != logging.INFO {
		t.Fatalf("Log level is supposed to be INFO by default")
	}

	ptr := reflect.ValueOf(rlogger.f).Pointer()
	ReloadRuntimeLogs()
	if reflect.ValueOf(rlogger.f).Pointer() != ptr {
		t.Fatalf("The logger must not be reloaded when writing on Stderr")
	}

	/* */
	core.RunLog = "/"
	ReloadRuntimeLogs()
	if rlogger.f != os.Stderr {
		t.Fatalf("Opening an invalid file must fallback to Stderr")
	}

	/* */
	f, err := os.CreateTemp("", "mirrorbits-tests")
	if err != nil {
		t.Errorf("Unable to create a temporary file: %s", err.Error())
		return
	}
	defer os.Remove(f.Name())

	core.RunLog = f.Name()
	core.Debug = true

	ReloadRuntimeLogs()

	if logging.GetLevel("main") != logging.DEBUG {
		t.Fatalf("Log level is supposed to be DEBUG")
	}

	if rlogger.f == os.Stderr {
		t.Fatalf("The output is expected to be a file, not Stderr")
	}

	/* */
	testString := "Testing42"
	log.Error(testString)

	buf, _ := io.ReadAll(f)
	if !strings.Contains(string(buf), testString) {
		t.Fatalf("The log doesn't contain the string %s", testString)
	}

	/* */
	core.RunLog = ""
	ReloadRuntimeLogs()

	if rlogger.f != os.Stderr {
		t.Fatalf("The output is expected to be Stderr")
	}

}

func TestOpenLogFile(t *testing.T) {
	path := t.TempDir()

	f, newfile, err := openLogFile(path + "/test1.log")
	if err != nil {
		t.Fatalf("Unexpected error: %s", err.Error())
	}

	if newfile == false {
		t.Fatalf("Expected new file")
	}

	content := []byte("It works!")
	n, err := f.Write(content)
	if err != nil {
		t.Fatalf("Unexpected write error: %s", err.Error())
	}
	if n != len(content) {
		t.Fatalf("Invalid number of bytes written")
	}
	f.Close()

	/* Reopen file to check newfile */
	f, newfile, err = openLogFile(path + "/test1.log")
	if err != nil {
		t.Fatalf("Unexpected error: %s", err.Error())
	}

	if newfile == true {
		t.Fatalf("Expected newfile to be false")
	}
	f.Close()

	/* Open invalid file */
	f, _, err = openLogFile("")
	if err == nil {
		t.Fatalf("Error expected while opening invalid file")
	}
	f.Close()
}

func TestSetDownloadLogWriter(t *testing.T) {
	if dlogger.l != nil || dlogger.f != nil {
		t.Fatalf("Precondition failed")
	}

	var buf bytes.Buffer

	setDownloadLogWriter(&buf, true)

	if dlogger.l == nil {
		t.Fatalf("Logger not created")
	}

	if buf.Len() == 0 {
		t.Fatalf("Buffer empty, expected header")
	}

	if !strings.HasPrefix(buf.String(), "#") {
		t.Fatalf("Header doesn't starts with '#'")
	}

	buf.Reset()

	/* */

	setDownloadLogWriter(&buf, false)

	if buf.Len() != 0 {
		t.Fatalf("Expected no content")
	}
}

func TestReloadDownloadLogs(t *testing.T) {
	// Not implemented because of GetConfig()
	// TODO need abstraction for GetConfig()
}

//type xResults struct {
//	FileInfo     filesystem.FileInfo
//	MapURL       string `json:"-"`
//	IP           string
//	ClientInfo   network.GeoIPRecord
//	MirrorList   Mirrors
//	ExcludedList Mirrors `json:",omitempty"`
//	Fallback     bool    `json:",omitempty"`
//}

func TestLogDownload(t *testing.T) {
	var buf bytes.Buffer

	dlogger.Close()

	// The next line isn't supposed to crash.
	LogDownload("", "GET", 500, nil, nil)

	setDownloadLogWriter(&buf, true)

	buf.Reset()

	// The next few lines arent't supposed to crash.
	LogDownload("", "GET", 200, nil, nil)
	LogDownload("", "GET", 302, nil, nil)
	LogDownload("", "GET", 404, nil, nil)
	LogDownload("", "GET", 500, nil, nil)
	LogDownload("", "GET", 501, nil, nil)

	if c := strings.Count(buf.String(), "\n"); c != 5 {
		t.Fatalf("Invalid number of lines, got %d, expected 5", c)
	}

	buf.Reset()

	/* Test a log line with 200 status code */
	p := &mirrors.Results{
		FileInfo: filesystem.FileInfo{
			Path: "/test/file.tgz",
		},
		MirrorList: mirrors.Mirrors{
			mirrors.Mirror{
				ID:            1,
				Name:          "m1",
				Asnum:         444,
				Distance:      99,
				CountryFields: []string{"FR", "UK", "DE"},
			},
			mirrors.Mirror{
				ID:   2,
				Name: "m2",
			},
		},
		IP: "192.168.0.1",
		ClientInfo: network.GeoIPRecord{
			ASNum: 444,
		},
		Fallback: true,
	}

	LogDownload("JSON", "GET", 200, p, nil)

	expected := "JSON 200 GET \"/test/file.tgz\" ip:192.168.0.1 mirror:m1 fallback:true sameasn:444 distance:99.00km countries:FR,UK,DE\n"
	if !strings.HasSuffix(buf.String(), expected) {
		t.Fatalf("Invalid log line:\nGot:\n%#vs\nExpected:\n%#v", buf.String(), expected)
	}

	buf.Reset()

	/* Test a log line with 404 status code */
	p = &mirrors.Results{
		FileInfo: filesystem.FileInfo{
			Path: "/test/file.tgz",
		},
		IP: "192.168.0.1",
	}

	LogDownload("JSON", "GET", 404, p, nil)

	expected = "JSON 404 GET \"/test/file.tgz\" ip:192.168.0.1\n"
	if !strings.HasSuffix(buf.String(), expected) {
		t.Fatalf("Invalid log line:\nGot:\n%#vs\nExpected:\n%#v", buf.String(), expected)
	}

	buf.Reset()

	/* Test a log line with 500 status code */
	p = &mirrors.Results{
		MirrorList: mirrors.Mirrors{
			mirrors.Mirror{
				ID:   1,
				Name: "m1",
			},
			mirrors.Mirror{
				ID:   2,
				Name: "m2",
			},
		},
	}

	LogDownload("JSON", "GET", 500, p, errors.New("test error"))

	expected = "JSON 500 GET \"\" ip: mirror:m1 error:test error\n"
	if !strings.HasSuffix(buf.String(), expected) {
		t.Fatalf("Invalid log line:\nGot:\n%#vs\nExpected:\n%#v", buf.String(), expected)
	}

	buf.Reset()

	/* Test a log line with 501 status code */
	p = &mirrors.Results{
		FileInfo: filesystem.FileInfo{
			Path: "/test/file.tgz",
		},
		IP: "192.168.0.1",
	}

	LogDownload("JSON", "GET", 501, p, errors.New("test error"))

	expected = "JSON 501 GET \"/test/file.tgz\" ip:192.168.0.1 error:test error\n"
	if !strings.HasSuffix(buf.String(), expected) {
		t.Fatalf("Invalid log line:\nGot:\n%#vs\nExpected:\n%#v", buf.String(), expected)
	}

	buf.Reset()

	/* Make sure we don't trip when there's a %s (aka a "verb") in the request */
	p = &mirrors.Results{
		FileInfo: filesystem.FileInfo{
			Path: "/test/%s/hacked",
		},
		IP: "192.168.0.1",
	}

	LogDownload("JSON", "GET", 404, p, nil)

	expected = "JSON 404 GET \"/test/%s/hacked\" ip:192.168.0.1\n"
	if !strings.HasSuffix(buf.String(), expected) {
		t.Fatalf("Invalid log line:\nGot:\n%#vs\nExpected:\n%#v", buf.String(), expected)
	}

	buf.Reset()
}

func TestConfiguredLogLevel(t *testing.T) {
	debug := core.Debug
	defer func() {
		core.Debug = debug
		SetConfiguration(nil)
		ReloadRuntimeLogs()
	}()

	core.Debug = false
	SetConfiguration(nil)

	if configuredLogLevel() != logging.INFO {
		t.Fatalf("Log level is supposed to be INFO without configuration")
	}

	SetConfiguration(&Configuration{LogLevel: "warning"})
	rlogger.f = nil
	ReloadRuntimeLogs()

	if logging.GetLevel("main") != logging.WARNING {
		t.Fatalf("Log level is supposed to be WARNING, got %s", logging.GetLevel("main"))
	}

	// The level must also be applied when the logger is not reopened
	SetConfiguration(&Configuration{LogLevel: "ERROR"})
	ReloadRuntimeLogs()

	if logging.GetLevel("main") != logging.ERROR {
		t.Fatalf("Log level is supposed to be ERROR, got %s", logging.GetLevel("main"))
	}

	core.Debug = true
	ReloadRuntimeLogs()
	rlogger.f = nil
	ReloadRuntimeLogs()

	if logging.GetLevel("main") != logging.DEBUG {
		t.Fatalf("The -debug flag must take precedence over LogLevel")
	}
}

func TestLogFilePaths(t *testing.T) {
	// Test the combination of the LogDir, AccessLog and RuntimeLog options.
	// Note that runtime logs go either to a file or to stderr, while
	// access logs go either to a file or are disabled.

	defer func() {
		SetConfiguration(nil)
		ReloadRuntimeLogs()
		ReloadDownloadLogs()
	}()

	tests := map[string]struct {
		logDir string
		accessLog string
		runtimeLog string
		expectedRuntimeFilename string
		expectedAccessFilename string
	} {
		// Defaults: runtime log goes to stderr, access log is disabled 
		"logs_unset": {
			logDir: "/var/log/",
			accessLog: "",
			runtimeLog: "",
		},
		// Relative names are created in LogDir
		"relative_names": {
			logDir: "/var/log/",
			accessLog: "access.log",
			runtimeLog: "runtime.log",
			expectedAccessFilename: "/var/log/access.log",
			expectedRuntimeFilename: "/var/log/runtime.log",
		},
		// Absolute paths are used as is
		"absolute_paths": {
			logDir: "/var/log/",
			accessLog: "/foo/access.log",
			runtimeLog: "/bar/runtime.log",
			expectedAccessFilename: "/foo/access.log",
			expectedRuntimeFilename: "/bar/runtime.log",
		},
		// Relative names without LogDir are ignored
		"empty_log_dir": {
			logDir: "",
			accessLog: "access.log",
			runtimeLog: "runtime.log",
		},
	}

	for name, test := range tests {
		testDir := t.TempDir()
		t.Run(name, func(t *testing.T) {
			// Prepend testdir to paths
			if test.logDir != "" {
				test.logDir = filepath.Join(testDir, test.logDir)
				os.MkdirAll(test.logDir, 0755)
			}
			if test.accessLog != "" && strings.HasPrefix(test.accessLog, "/") {
				test.accessLog = filepath.Join(testDir, test.accessLog)
				os.MkdirAll(filepath.Dir(test.accessLog), 0755)
			}
			if test.runtimeLog != "" && strings.HasPrefix(test.runtimeLog, "/") {
				test.runtimeLog = filepath.Join(testDir, test.runtimeLog)
				os.MkdirAll(filepath.Dir(test.runtimeLog), 0755)
			}
			if test.expectedAccessFilename != "" {
				test.expectedAccessFilename = filepath.Join(testDir, test.expectedAccessFilename)
			}
			if test.expectedRuntimeFilename != "" {
				test.expectedRuntimeFilename = filepath.Join(testDir, test.expectedRuntimeFilename)
			}
		
			// Configure mirrorbits
			SetConfiguration(&Configuration{
				LogDir: test.logDir,
				AccessLog: test.accessLog,
				RuntimeLog: test.runtimeLog,
			})
			ReloadRuntimeLogs()
			ReloadDownloadLogs()

			// Test runtime log
			if test.expectedRuntimeFilename == "" && rlogger.f != os.Stderr {
				t.Fatal("The runtime log is expected to go to Stderr")
			}
			if test.expectedRuntimeFilename != "" {
				if rlogger.f == os.Stderr {
					t.Fatal("The runtime log is expected to go to a file")
				}
				if rlogger.f.Name() != test.expectedRuntimeFilename {
					t.Fatalf("The runtime log is expected in %s, got %s", test.expectedRuntimeFilename, rlogger.f.Name())
				}
				testString := "Testing42"
				log.Error(testString)
				buf, _ := os.ReadFile(test.expectedRuntimeFilename)
				if !strings.Contains(string(buf), testString) {
					t.Fatalf("The runtime log doesn't contain the string %s", testString)
				}
			}

			// Test access log
			if test.expectedAccessFilename == "" && dlogger.l != nil {
				t.Fatal("The access log is expected to be disabled")
			}
			if test.expectedAccessFilename != "" {
				if dlogger.l == nil {
					t.Fatal("The access log is expected to be enabled")
				}
				if _, err := os.Stat(test.expectedAccessFilename); err != nil {
					t.Fatalf("The access log is expected in %s", test.expectedAccessFilename)
				}
			}
		})
	}
}
			
func TestLogFlagPrecedence(t *testing.T) {
	// Test that the -log flag takes precedence over RuntimeLog

	runLog := core.RunLog
	defer func() {
		core.RunLog = runLog
		SetConfiguration(nil)
		ReloadRuntimeLogs()
	}()

	dir := t.TempDir()

	// Configure mirrorbits to log to a file, ensure it works
	SetConfiguration(&Configuration{
		LogDir: dir,
		RuntimeLog: "runtime.log",
	})
	ReloadRuntimeLogs()
	if rlogger.f.Name() != dir + "/runtime.log" {
		t.Fatalf("The runtime log is expected in %s", dir + "/runtime.log")
	}

	// Set the -log flag and validate that it takes precedence
	core.RunLog = dir + "/flag.log"
	ReloadRuntimeLogs()
	if rlogger.f.Name() != core.RunLog {
		t.Fatalf("The runtime log is expected in %s", core.RunLog)
	}
}
