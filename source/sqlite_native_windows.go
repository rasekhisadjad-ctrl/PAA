//go:build windows

package main

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

var sqliteDLL = syscall.NewLazyDLL("winsqlite3.dll")
var sqlOpen = sqliteDLL.NewProc("sqlite3_open_v2")
var sqlClose = sqliteDLL.NewProc("sqlite3_close")
var sqlExec = sqliteDLL.NewProc("sqlite3_exec")
var sqlErrmsg = sqliteDLL.NewProc("sqlite3_errmsg")
var sqlPrepare = sqliteDLL.NewProc("sqlite3_prepare_v2")
var sqlFinalize = sqliteDLL.NewProc("sqlite3_finalize")
var sqlBind = sqliteDLL.NewProc("sqlite3_bind_blob")
var sqlStep = sqliteDLL.NewProc("sqlite3_step")
var sqlReadonly = sqliteDLL.NewProc("sqlite3_stmt_readonly")
var sqlColumnCount = sqliteDLL.NewProc("sqlite3_column_count")
var sqlColumnName = sqliteDLL.NewProc("sqlite3_column_name")
var sqlColumnType = sqliteDLL.NewProc("sqlite3_column_type")
var sqlColumnInt64 = sqliteDLL.NewProc("sqlite3_column_int64")
var sqlColumnText = sqliteDLL.NewProc("sqlite3_column_text")
var sqlColumnBlob = sqliteDLL.NewProc("sqlite3_column_blob")
var sqlColumnBytes = sqliteDLL.NewProc("sqlite3_column_bytes")
var sqliteStringLength = syscall.NewLazyDLL("kernel32.dll").NewProc("lstrlenA")
var sqliteCopyMemory = syscall.NewLazyDLL("ntdll.dll").NewProc("RtlMoveMemory")

type nativeSQLite struct {
	ptr             uintptr
	reportingBudget atomic.Int64
}
type nativeStatement struct{ ptr uintptr }

func sqliteOpen(path string) (*nativeSQLite, error) {
	if err := sqliteDLL.Load(); err != nil {
		return nil, fmt.Errorf("Windows SQLite unavailable: %w", err)
	}
	p, e := syscall.BytePtrFromString(path)
	if e != nil {
		return nil, e
	}
	var handle uintptr
	r, _, _ := sqlOpen.Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&handle)), 6, 0)
	runtime.KeepAlive(p)
	if r != 0 {
		return nil, fmt.Errorf("SQLite open failed: %d", r)
	}
	return &nativeSQLite{ptr: handle}, nil
}
func (d *nativeSQLite) close() {
	if d.ptr != 0 {
		sqlClose.Call(d.ptr)
		sqliteReportingConnections.Delete(d.ptr)
		d.ptr = 0
	}
}
func (d *nativeSQLite) err() error {
	p, _, _ := sqlErrmsg.Call(d.ptr)
	if p == 0 {
		return errors.New("SQLite error")
	}
	return errors.New(goSQLiteCString(p))
}
func goSQLiteCString(p uintptr) string {
	if p == 0 {
		return ""
	}
	n, _, _ := sqliteStringLength.Call(p)
	return string(goSQLiteBytes(p, min(n, 1<<20)))
}

// SQLite owns the returned address. Copy its bytes before another SQLite
// operation can invalidate them, without converting that address to a Go pointer.
func goSQLiteBytes(p, n uintptr) []byte {
	if p == 0 || n == 0 {
		return nil
	}
	b := make([]byte, n)
	sqliteCopyMemory.Call(uintptr(unsafe.Pointer(unsafe.SliceData(b))), p, n)
	return b
}
func (d *nativeSQLite) exec(sql string) error {
	p, e := syscall.BytePtrFromString(sql)
	if e != nil {
		return e
	}
	r, _, _ := sqlExec.Call(d.ptr, uintptr(unsafe.Pointer(p)), 0, 0, 0)
	runtime.KeepAlive(p)
	if r != 0 {
		return d.err()
	}
	return nil
}
func (d *nativeSQLite) prepare(sql string) (*nativeStatement, error) {
	p, e := syscall.BytePtrFromString(sql)
	if e != nil {
		return nil, e
	}
	var st uintptr
	r, _, _ := sqlPrepare.Call(d.ptr, uintptr(unsafe.Pointer(p)), ^uintptr(0), uintptr(unsafe.Pointer(&st)), 0)
	runtime.KeepAlive(p)
	if r != 0 {
		return nil, d.err()
	}
	if st == 0 {
		return nil, errors.New("empty SQL")
	}
	return &nativeStatement{st}, nil
}
func (s *nativeStatement) close() {
	if s.ptr != 0 {
		sqlFinalize.Call(s.ptr)
		s.ptr = 0
	}
}
func (s *nativeStatement) bindBlob(idx int, b []byte) error {
	var p uintptr
	if len(b) > 0 {
		p = uintptr(unsafe.Pointer(&b[0]))
	}
	r, _, _ := sqlBind.Call(s.ptr, uintptr(idx), p, uintptr(len(b)), ^uintptr(0))
	runtime.KeepAlive(b)
	if r != 0 {
		return fmt.Errorf("SQLite bind failed: %d", r)
	}
	return nil
}
func (s *nativeStatement) step() (bool, error) {
	r, _, _ := sqlStep.Call(s.ptr)
	if r == 100 {
		return true, nil
	}
	if r == 101 {
		return false, nil
	}
	return false, fmt.Errorf("SQLite step failed: %d", r)
}
func (s *nativeStatement) readonly() bool { r, _, _ := sqlReadonly.Call(s.ptr); return r != 0 }
func (s *nativeStatement) columns() int   { r, _, _ := sqlColumnCount.Call(s.ptr); return int(r) }
func (s *nativeStatement) columnName(i int) string {
	r, _, _ := sqlColumnName.Call(s.ptr, uintptr(i))
	return goSQLiteCString(r)
}
func (s *nativeStatement) columnValue(i int) any {
	t, _, _ := sqlColumnType.Call(s.ptr, uintptr(i))
	switch t {
	case 5:
		return nil
	case 1:
		r, _, _ := sqlColumnInt64.Call(s.ptr, uintptr(i))
		return int64(r)
	case 2:
		p, _, _ := sqlColumnText.Call(s.ptr, uintptr(i))
		n, _, _ := sqlColumnBytes.Call(s.ptr, uintptr(i))
		if p == 0 || n == 0 {
			return nil
		}
		f, err := strconv.ParseFloat(string(goSQLiteBytes(p, n)), 64)
		if err != nil {
			return nil
		}
		return f
	case 4:
		p, _, _ := sqlColumnBlob.Call(s.ptr, uintptr(i))
		n, _, _ := sqlColumnBytes.Call(s.ptr, uintptr(i))
		if n == 0 {
			return []byte{}
		}
		return goSQLiteBytes(p, n)
	default:
		p, _, _ := sqlColumnText.Call(s.ptr, uintptr(i))
		n, _, _ := sqlColumnBytes.Call(s.ptr, uintptr(i))
		if n == 0 {
			return ""
		}
		return string(goSQLiteBytes(p, n))
	}
}

var sqlLimit = sqliteDLL.NewProc("sqlite3_limit")
var sqlProgress = sqliteDLL.NewProc("sqlite3_progress_handler")
var sqliteReportingConnections sync.Map
var sqlReportProgressCallback = syscall.NewCallbackCDecl(func(handle uintptr) uintptr {
	d, ok := sqliteReportingConnections.Load(handle)
	if !ok || d.(*nativeSQLite).reportingBudget.Add(1) > 1000 {
		return 1
	}
	return 0
})

func (d *nativeSQLite) reportingLimits() {
	sqlLimit.Call(d.ptr, 0, 1<<20)
	sqlLimit.Call(d.ptr, 2, 100)
	sqlLimit.Call(d.ptr, 4, 8)
	d.reportingBudget.Store(0)
	sqliteReportingConnections.Store(d.ptr, d)
	sqlProgress.Call(d.ptr, 1000, sqlReportProgressCallback, d.ptr)
}
