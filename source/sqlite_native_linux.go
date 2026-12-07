//go:build !windows

package main

/*
#cgo LDFLAGS: -lsqlite3
#include <stdlib.h>
#include <sqlite3.h>
static int paa_open(const char *p,sqlite3 **db){return sqlite3_open_v2(p,db,SQLITE_OPEN_READWRITE|SQLITE_OPEN_CREATE|SQLITE_OPEN_FULLMUTEX,0);}
static int paa_report_progress(void *p){return ++(*(int*)p)>1000;}
static void paa_report_limits(sqlite3 *db,void *p){sqlite3_progress_handler(db,1000,paa_report_progress,p);}
static int paa_bind(sqlite3_stmt *stmt,int idx,const void* b,int n){return sqlite3_bind_blob(stmt,idx,b,n,SQLITE_TRANSIENT);}
*/
import "C"
import (
	"errors"
	"fmt"
	"unsafe"
)

type nativeSQLite struct {
	ptr             *C.sqlite3
	reportingBudget *C.int
}
type nativeStatement struct{ ptr *C.sqlite3_stmt }

func sqliteOpen(path string) (*nativeSQLite, error) {
	p := C.CString(path)
	defer C.free(unsafe.Pointer(p))
	var d *C.sqlite3
	if C.paa_open(p, &d) != C.SQLITE_OK {
		return nil, errors.New("SQLite open failed")
	}
	return &nativeSQLite{ptr: d}, nil
}
func (d *nativeSQLite) close() {
	if d.ptr != nil {
		C.sqlite3_close(d.ptr)
		if d.reportingBudget != nil {
			C.free(unsafe.Pointer(d.reportingBudget))
			d.reportingBudget = nil
		}
		d.ptr = nil
	}
}
func (d *nativeSQLite) err() error { return errors.New(C.GoString(C.sqlite3_errmsg(d.ptr))) }
func (d *nativeSQLite) exec(sql string) error {
	p := C.CString(sql)
	defer C.free(unsafe.Pointer(p))
	if C.sqlite3_exec(d.ptr, p, nil, nil, nil) != C.SQLITE_OK {
		return d.err()
	}
	return nil
}
func (d *nativeSQLite) prepare(sql string) (*nativeStatement, error) {
	p := C.CString(sql)
	defer C.free(unsafe.Pointer(p))
	var st *C.sqlite3_stmt
	if C.sqlite3_prepare_v2(d.ptr, p, -1, &st, nil) != C.SQLITE_OK {
		return nil, d.err()
	}
	if st == nil {
		return nil, fmt.Errorf("empty SQL")
	}
	return &nativeStatement{st}, nil
}
func (s *nativeStatement) close() {
	if s.ptr != nil {
		C.sqlite3_finalize(s.ptr)
		s.ptr = nil
	}
}
func (s *nativeStatement) bindBlob(idx int, b []byte) error {
	var p unsafe.Pointer
	if len(b) > 0 {
		p = unsafe.Pointer(&b[0])
	}
	if C.paa_bind(s.ptr, C.int(idx), p, C.int(len(b))) != C.SQLITE_OK {
		return fmt.Errorf("SQLite bind failed")
	}
	return nil
}
func (s *nativeStatement) step() (bool, error) {
	rc := C.sqlite3_step(s.ptr)
	if rc == C.SQLITE_ROW {
		return true, nil
	}
	if rc == C.SQLITE_DONE {
		return false, nil
	}
	return false, fmt.Errorf("SQLite step failed %d", rc)
}
func (s *nativeStatement) readonly() bool { return C.sqlite3_stmt_readonly(s.ptr) != 0 }
func (s *nativeStatement) columns() int   { return int(C.sqlite3_column_count(s.ptr)) }
func (s *nativeStatement) columnName(i int) string {
	return C.GoString(C.sqlite3_column_name(s.ptr, C.int(i)))
}
func (s *nativeStatement) columnValue(i int) any {
	t := C.sqlite3_column_type(s.ptr, C.int(i))
	switch t {
	case C.SQLITE_NULL:
		return nil
	case C.SQLITE_INTEGER:
		return int64(C.sqlite3_column_int64(s.ptr, C.int(i)))
	case C.SQLITE_FLOAT:
		return float64(C.sqlite3_column_double(s.ptr, C.int(i)))
	case C.SQLITE_BLOB:
		b := C.sqlite3_column_blob(s.ptr, C.int(i))
		return C.GoBytes(b, C.sqlite3_column_bytes(s.ptr, C.int(i)))
	default:
		p := C.sqlite3_column_text(s.ptr, C.int(i))
		return C.GoString((*C.char)(unsafe.Pointer(p)))
	}
}

func (d *nativeSQLite) reportingLimits() {
	C.sqlite3_limit(d.ptr, C.SQLITE_LIMIT_LENGTH, 1<<20)
	C.sqlite3_limit(d.ptr, C.SQLITE_LIMIT_COLUMN, 100)
	C.sqlite3_limit(d.ptr, C.SQLITE_LIMIT_COMPOUND_SELECT, 8)
	d.reportingBudget = (*C.int)(C.calloc(1, C.size_t(C.sizeof_int)))
	C.paa_report_limits(d.ptr, unsafe.Pointer(d.reportingBudget))
}
