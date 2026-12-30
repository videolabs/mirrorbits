// Copyright (c) 2014-2019 Ludovic Fauvet
// Licensed under the MIT license

package logs

import (
	"bytes"
	"fmt"
	"io"
	stdlog "log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	. "github.com/etix/mirrorbits/config"
	"github.com/etix/mirrorbits/core"
	"github.com/etix/mirrorbits/mirrors"
	"github.com/op/go-logging"
)

var (
	log     = logging.MustGetLogger("main")
	rlogger runtimeLogger
	dlogger downloadsLogger
)

type runtimeLogger struct {
	f *os.File
}

type downloadsLogger struct {
	sync.RWMutex
	l *stdlog.Logger
	f io.WriteCloser
}

func (d *downloadsLogger) Close() {
	if d.f != nil {
		d.f.Close()
		d.f = nil
	}
	d.l = nil
}

// ReloadLogs will reopen the logs to allow rotations
func ReloadLogs() {
	ReloadRuntimeLogs()
	if core.Daemon {
		ReloadDownloadLogs()
	}
}

func isTerminal(f *os.File) bool {
	stat, _ := f.Stat()
	if (stat.Mode() & os.ModeCharDevice) != 0 {
		return true
	}
	return false
}

// ReloadRuntimeLogs reopens the runtime logs for writing
func ReloadRuntimeLogs() {
	runLog := runtimeLogFile()

	if rlogger.f == os.Stderr && runLog == "" {
		// Logger already set up and connected to the console.
		// Don't reload to avoid breaking journald, but apply
		// the log level in case it changed.
		if !core.Debug {
			logging.SetLevel(configuredLogLevel(), "main")
		}
		return
	}

	if rlogger.f != nil && rlogger.f != os.Stderr {
		rlogger.f.Close()
	}

	if runLog != "" {
		var err error
		rlogger.f, _, err = openLogFile(runLog)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Cannot open log file %s for writing\n", runLog)
			rlogger.f = os.Stderr
		}
	} else {
		rlogger.f = os.Stderr
	}

	logBackend := logging.NewLogBackend(rlogger.f, "", 0)
	logBackend.Color = isTerminal(rlogger.f) //TODO make color optional

	logging.SetBackend(logBackend)

	if core.Debug {
		logging.SetFormatter(logging.MustStringFormatter("%{shortfile:-20s}%{time:2006/01/02 15:04:05.000 MST} %{message}"))
		logging.SetLevel(logging.DEBUG, "main")
	} else {
		logging.SetFormatter(logging.MustStringFormatter("%{time:2006/01/02 15:04:05.000 MST} %{message}"))
		logging.SetLevel(configuredLogLevel(), "main")
	}
}

// logFilePath returns the path of a log file set in the configuration.
// Absolute paths are used as is, relative ones are created in LogDir.
// An empty string is returned when the log is disabled.
func logFilePath(name string) string {
	if name == "" || filepath.IsAbs(name) {
		return name
	}
	if GetConfig().LogDir == "" {
		return ""
	}
	return filepath.Join(GetConfig().LogDir, name)
}

// runtimeLogFile returns the file where the runtime logs are written,
// or an empty string if the config is not loaded yet. The -log flag
// takes precedence over the RuntimeLog option.
func runtimeLogFile() string {
	if core.RunLog != "" {
		return core.RunLog
	}
	if !IsConfigLoaded() {
		return ""
	}
	return logFilePath(GetConfig().RuntimeLog)
}

// accessLogFile returns the file where the access logs are written,
// or an empty string if the config is not loaded yet.
func accessLogFile() string {
	if !IsConfigLoaded() {
		return ""
	}
	return logFilePath(GetConfig().AccessLog)
}

// configuredLogLevel returns the log level set in the configuration,
// or INFO if no configuration is loaded yet
func configuredLogLevel() logging.Level {
	if !IsConfigLoaded() {
		return logging.INFO
	}
	level, err := logging.LogLevel(GetConfig().LogLevel)
	if err != nil {
		return logging.INFO
	}
	return level
}

func openLogFile(logfile string) (*os.File, bool, error) {
	newfile := true

	s, _ := os.Stat(logfile)
	if s != nil && s.Size() > 0 {
		newfile = false
	}

	f, err := os.OpenFile(logfile, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0664)
	if err != nil {
		return nil, false, err
	}

	return f, newfile, nil
}

func setDownloadLogWriter(writer io.Writer, createHeader bool) {
	dlogger.l = stdlog.New(writer, "", stdlog.Ldate|stdlog.Lmicroseconds)

	if createHeader {
		var buf bytes.Buffer
		hostname, _ := os.Hostname()
		fmt.Fprintf(&buf, "# Log file created at: %s\n", time.Now().Format("2006/01/02 15:04:05"))
		fmt.Fprintf(&buf, "# Running on machine: %s\n", hostname)
		fmt.Fprintf(&buf, "# Binary: Built with %s %s for %s/%s\n", runtime.Compiler, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		writer.Write(buf.Bytes())
	}
}

// ReloadDownloadLogs reopens the download logs for writing
func ReloadDownloadLogs() {
	dlogger.Lock()
	defer dlogger.Unlock()

	dlogger.Close()

	logfile := accessLogFile()
	if logfile == "" {
		return
	}

	f, createHeader, err := openLogFile(logfile)
	if err != nil {
		log.Criticalf("Cannot open log file %s", logfile)
		return
	}

	setDownloadLogWriter(f, createHeader)
}

// LogDownload writes a download result to the logs
func LogDownload(typ string, method string, statuscode int, p *mirrors.Results, err error) {
	dlogger.RLock()
	defer dlogger.RUnlock()

	if dlogger.l == nil {
		// Logs are disabled
		return
	}

	var path, ip string
	if p != nil {
		path = p.FileInfo.Path
		ip = p.IP
	}

	errstr := "<unknown>"
	if err != nil {
		errstr = err.Error()
	}

	line := fmt.Sprintf("%s %d %s \"%s\" ip:%s", typ, statuscode, method, path, ip)

	if (statuscode == 302 || statuscode == 200) && p != nil && len(p.MirrorList) > 0 {
		var distance, countries string
		m := p.MirrorList[0]
		distance = strconv.FormatFloat(float64(m.Distance), 'f', 2, 32)
		countries = strings.Join(m.CountryFields, ",")
		fallback := ""
		if p.Fallback == true {
			fallback = " fallback:true"
		}
		sameASNum := ""
		if m.Asnum > 0 && m.Asnum == p.ClientInfo.ASNum {
			sameASNum = "same"
		}
		line += fmt.Sprintf(" mirror:%s%s %sasn:%d distance:%skm countries:%s",
			m.Name, fallback, sameASNum, m.Asnum, distance, countries)
	} else if statuscode == 404 && p != nil {
		// nothing to add to the log line
	} else if statuscode == 500 && p != nil {
		mirrorName := "unknown"
		if len(p.MirrorList) > 0 {
			mirrorName = p.MirrorList[0].Name
		}
		line += fmt.Sprintf(" mirror:%s error:%s", mirrorName, errstr)
	} else {
		line += fmt.Sprintf(" error:%s", errstr)
	}

	dlogger.l.Print(line)
}
