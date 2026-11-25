package main

// Adjacent mkdir locks deliberately use a filesystem namespace operation,
// rather than assuming Windows and Unix advisory-lock APIs interoperate over
// SMB. Every cooperating writer locks before reading and holds through replace.
import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type documentLock struct{ target, path, token string }
type documentLockOwner struct {
	Version   int    `json:"version"`
	Token     string `json:"token"`
	Host      string `json:"host"`
	PID       int    `json:"pid"`
	CreatedAt string `json:"created_at"`
}

var errDocumentChanged = errors.New("document changed before replacement")

func acquireDocumentLock(file string, timeout time.Duration) (*documentLock, error) {
	abs, err := filepath.Abs(file)
	if err != nil {
		return nil, err
	}
	if resolved, e := filepath.EvalSymlinks(abs); e == nil {
		abs = resolved
	} else if !os.IsNotExist(e) {
		return nil, e
	}
	lock := &documentLock{target: abs, path: abs + ".remark-write.lock"}
	var nonce [16]byte
	if _, err = rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	lock.token = hex.EncodeToString(nonce[:])
	deadline := time.Now().Add(timeout)
	for {
		err = os.Mkdir(lock.path, 0700)
		if err == nil {
			break
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("document writer lock is busy: %s (inspect owner-*.json; crashed locks require explicit recovery)", lock.path)
		}
		time.Sleep(25 * time.Millisecond)
	}
	host, _ := os.Hostname()
	data, _ := json.Marshal(documentLockOwner{1, lock.token, host, os.Getpid(), time.Now().UTC().Format(time.RFC3339Nano)})
	owner := filepath.Join(lock.path, "owner-"+lock.token+".json")
	f, err := os.OpenFile(owner, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err == nil {
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		closeErr := f.Close()
		if err == nil {
			err = closeErr
		}
	}
	if err != nil {
		os.Remove(owner)
		os.Remove(lock.path)
		return nil, err
	}
	return lock, nil
}

func (lock *documentLock) release() error {
	ownerPath := filepath.Join(lock.path, "owner-"+lock.token+".json")
	data, err := os.ReadFile(ownerPath)
	if err != nil {
		return err
	}
	var owner documentLockOwner
	if err = json.Unmarshal(data, &owner); err != nil {
		return err
	}
	if owner.Token != lock.token {
		return fmt.Errorf("document lock ownership changed; retained %s", lock.path)
	}
	if err = os.Remove(ownerPath); err != nil {
		return err
	}
	return os.Remove(lock.path)
}

// A temp file prevents unlocked readers seeing a truncated document. The last
// hash check detects ordinary editor changes up to replacement; arbitrary
// editors that do not honor the lock remain outside the cooperative guarantee.
func replaceDocument(path string, data []byte, expectedHash string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".remark-tmp-*")
	if err != nil {
		return err
	}
	name := f.Name()
	defer os.Remove(name)
	if err = f.Chmod(st.Mode().Perm()); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	current, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if hashBytes(current) != expectedHash {
		return errDocumentChanged
	}
	if err = os.Rename(name, path); err != nil {
		return err
	}
	if runtime.GOOS != "windows" {
		dir, e := os.Open(filepath.Dir(path))
		if e != nil {
			return e
		}
		e = dir.Sync()
		closeErr = dir.Close()
		if e != nil {
			return e
		}
		return closeErr
	}
	return nil
}
