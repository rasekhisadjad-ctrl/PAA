package main

import (
	"archive/zip"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

const backupStreamMagic = "PAABACKUP2"
const backupChunkSize = 1 << 20
const maxBackupUpload int64 = 64 << 30
const maxBackupExpanded uint64 = 128 << 30

// Each frame authenticates its sequence number and size. A zero-size terminal
// frame authenticates completeness, including exact multiples of a chunk.
func backupFrameAAD(index uint64, length uint32, archiveID []byte) []byte {
	var aad [38]byte
	copy(aad[:], backupStreamMagic)
	binary.BigEndian.PutUint64(aad[10:18], index)
	binary.BigEndian.PutUint32(aad[18:22], length)
	copy(aad[22:], archiveID)
	return aad[:]
}
func backupCipher(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
func writeBackupStream(dst io.Writer, src io.Reader, key []byte) error {
	gcm, err := backupCipher(key)
	if err != nil {
		return err
	}
	if _, err = io.WriteString(dst, backupStreamMagic); err != nil {
		return err
	}
	archiveID := make([]byte, 16)
	if _, err = rand.Read(archiveID); err != nil {
		return err
	}
	if _, err = dst.Write(archiveID); err != nil {
		return err
	}
	plain := make([]byte, backupChunkSize)
	encrypted := make([]byte, 0, backupChunkSize+gcm.Overhead())
	nonce := make([]byte, gcm.NonceSize())
	for index := uint64(0); ; index++ {
		n, readErr := io.ReadFull(src, plain)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return readErr
		}
		if _, err = rand.Read(nonce); err != nil {
			return err
		}
		if err = binary.Write(dst, binary.BigEndian, uint32(n)); err != nil {
			return err
		}
		if _, err = dst.Write(nonce); err != nil {
			return err
		}
		frame := gcm.Seal(encrypted[:0], nonce, plain[:n], backupFrameAAD(index, uint32(n), archiveID))
		if _, err = dst.Write(frame); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
	}
}
func readBackupStream(dst io.Writer, src io.Reader, key []byte) error {
	gcm, err := backupCipher(key)
	if err != nil {
		return err
	}
	archiveID := make([]byte, 16)
	if _, err = io.ReadFull(src, archiveID); err != nil {
		return err
	}
	nonce := make([]byte, gcm.NonceSize())
	encrypted := make([]byte, backupChunkSize+gcm.Overhead())
	plain := make([]byte, 0, backupChunkSize)
	for index := uint64(0); ; index++ {
		var size uint32
		if err = binary.Read(src, binary.BigEndian, &size); err != nil {
			return err
		}
		if size > backupChunkSize {
			return errors.New("invalid backup frame size")
		}
		if _, err = io.ReadFull(src, nonce); err != nil {
			return err
		}
		frame := encrypted[:int(size)+gcm.Overhead()]
		if _, err = io.ReadFull(src, frame); err != nil {
			return err
		}
		decoded, err := gcm.Open(plain[:0], nonce, frame, backupFrameAAD(index, size, archiveID))
		if err != nil {
			return err
		}
		if size == 0 {
			var extra [1]byte
			if _, err = io.ReadFull(src, extra[:]); err != io.EOF {
				return errors.New("trailing backup data")
			}
			return nil
		}
		if _, err = dst.Write(decoded); err != nil {
			return err
		}
	}
}

func openBackupArchive(dataDir, path string) (*zip.Reader, func(), error) {
	source, err := os.Open(path)
	if err != nil {
		return nil, func() {}, err
	}
	defer source.Close()
	var magic [10]byte
	if _, err = io.ReadFull(source, magic[:]); err != nil {
		return nil, func() {}, err
	}
	if string(magic[:]) == backupMagic {
		if _, err = source.Seek(0, io.SeekStart); err != nil {
			return nil, func() {}, err
		}
		data, err := io.ReadAll(io.LimitReader(source, (256<<20)+1))
		if err != nil || len(data) > 256<<20 {
			return nil, func() {}, errors.New("legacy backup exceeds restore limit")
		}
		archive, err := inspectBackupArchive(dataDir, data)
		return archive, func() {}, err
	}
	if string(magic[:]) != backupStreamMagic {
		return nil, func() {}, errors.New("backup signature invalid")
	}
	key, err := ensureBackupKey(dataDir)
	if err != nil {
		return nil, func() {}, err
	}
	disk, err := os.CreateTemp("", "paa-restore-zip-")
	if err != nil {
		return nil, func() {}, err
	}
	cleanup := func() { disk.Close(); os.Remove(disk.Name()) }
	if err = readBackupStream(disk, source, key); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	info, err := disk.Stat()
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	archive, err := zip.NewReader(disk, info.Size())
	if err == nil {
		err = validateBackupArchive(archive, maxBackupExpanded)
	}
	if err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return archive, cleanup, nil
}
