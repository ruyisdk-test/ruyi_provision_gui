// Package disk provides disk image writing functionality for Windows
package provision

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"
)

const (
	MinBlockSize     = 512             // 512 bytes
	MaxBlockSize     = 16 * 1024 * 1024 // 16MB
	DefaultBlockSize = 1024 * 1024     // 1MB
	MaxDiskNumber    = 99
)

var (
	ErrEmptyImagePath    = errors.New("image path cannot be empty")
	ErrInvalidDiskNumber = errors.New("disk number must be between 0 and 99")
	ErrInvalidBlockSize  = errors.New("block size must be between 512 and 16MB")
	ErrFileNotFound      = errors.New("image file not found")
	ErrWriteFailed       = errors.New("disk write failed")
	ErrNotSupported      = errors.New("direct disk writing is not supported on this platform")
)

// Writer handles writing disk images to physical drives
type Writer struct {
	ImagePath  string
	DiskPath   string
	BlockSize  int64
	OnProgress func(current, total int64)
	OnStatus   func(string)
}

// NewWriter creates a new Writer instance with default block size
func NewWriter(imagePath, diskPath string, blockSize int64) *Writer {
	if blockSize == 0 {
		blockSize = DefaultBlockSize
	}

	return &Writer{
		ImagePath: imagePath,
		DiskPath:  diskPath,
		BlockSize: blockSize,
	}
}

// NewWriterFromDiskNumber creates a Writer from disk number
func NewWriterFromDiskNumber(imagePath string, diskNumber int, blockSize int64) (*Writer, error) {
	if diskNumber < 0 || diskNumber > MaxDiskNumber {
		return nil, ErrInvalidDiskNumber
	}

	var diskPath string
	if runtime.GOOS == "windows" {
		// Use 4 backslashes to get 2 literal backslashes in the raw string
		diskPath = fmt.Sprintf(`\\\\.\PhysicalDrive%d`, diskNumber)
	} else {
		diskPath = fmt.Sprintf("/dev/sd%c", 'a'+diskNumber)
	}

	return NewWriter(imagePath, diskPath, blockSize), nil
}

// Validate validates the writer configuration
func (w *Writer) Validate() error {
	if w.ImagePath == "" {
		return ErrEmptyImagePath
	}

	if w.DiskPath == "" {
		return errors.New("disk path cannot be empty")
	}

	if w.BlockSize < MinBlockSize || w.BlockSize > MaxBlockSize {
		return ErrInvalidBlockSize
	}

	return nil
}

// GetImageSize returns the size of the image file in bytes
func (w *Writer) GetImageSize() (int64, error) {
	info, err := os.Stat(w.ImagePath)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, ErrFileNotFound
		}
		return 0, fmt.Errorf("failed to get file info: %w", err)
	}

	return info.Size(), nil
}

// OpenImage opens the image file for reading
func (w *Writer) OpenImage() (*os.File, error) {
	return os.Open(w.ImagePath)
}

// OpenDisk opens the physical disk for writing
func (w *Writer) OpenDisk() (*os.File, error) {
	// Windows requires O_RDWR mode for disk access
	return os.OpenFile(w.DiskPath, os.O_RDWR, 0)
}

// Write writes the image to the physical disk
func (w *Writer) Write() error {
	if err := w.Validate(); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}

	imageSize, err := w.GetImageSize()
	if err != nil {
		return fmt.Errorf("failed to get image size: %w", err)
	}

	imageFile, err := w.OpenImage()
	if err != nil {
		return fmt.Errorf("failed to open image: %w", err)
	}
	defer imageFile.Close()

	diskFile, err := w.OpenDisk()
	if err != nil {
		return fmt.Errorf("failed to open disk: %w", err)
	}
	defer diskFile.Close()

	return w.writeBuffered(imageFile, diskFile, imageSize)
}

// writeBuffered writes data using buffered I/O
func (w *Writer) writeBuffered(image, disk *os.File, size int64) error {
	buffer := make([]byte, w.BlockSize)
	var written int64
	startTime := time.Now()

	if w.OnProgress != nil {
		w.OnProgress(0, size)
	}
	if w.OnStatus != nil {
		w.OnStatus(fmt.Sprintf("Writing %.2f MB...", float64(size)/(1024*1024)))
	}

	for {
		n, err := image.Read(buffer)
		if n == 0 {
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("read error: %w", err)
			}
		}

		if _, err := disk.Write(buffer[:n]); err != nil {
			return fmt.Errorf("write error at offset %d: %w", written, err)
		}

		written += int64(n)

		// Update progress
		if w.OnProgress != nil {
			w.OnProgress(written, size)
		}

		// Update status periodically
		if written%(100*1024*1024) == 0 && w.OnStatus != nil {
			elapsed := time.Since(startTime).Seconds()
			mbWritten := float64(written) / (1024 * 1024)
			mbPerSec := mbWritten / elapsed
			w.OnStatus(fmt.Sprintf("Writing... %.1f MB (%.1f MB/s)", mbWritten, mbPerSec))
		}
	}

	if err := disk.Sync(); err != nil {
		return fmt.Errorf("sync error: %w", err)
	}

	// Final status
	if w.OnStatus != nil {
		elapsed := time.Since(startTime).Seconds()
		mbWritten := float64(written) / (1024 * 1024)
		mbPerSec := mbWritten / elapsed
		w.OnStatus(fmt.Sprintf("Write complete: %.1f MB in %.1f seconds (%.1f MB/s)",
			mbWritten, elapsed, mbPerSec))
	}

	return nil
}

// WriteResult contains statistics about a write operation
type WriteResult struct {
	BytesWritten int64
	Duration     time.Duration
	SpeedMBps    float64
}

// WriteWithStats writes the image and returns statistics
func (w *Writer) WriteWithStats() (*WriteResult, error) {
	if err := w.Validate(); err != nil {
		return nil, fmt.Errorf("validation failed: %w", err)
	}

	imageSize, err := w.GetImageSize()
	if err != nil {
		return nil, fmt.Errorf("failed to get image size: %w", err)
	}

	imageFile, err := w.OpenImage()
	if err != nil {
		return nil, fmt.Errorf("failed to open image: %w", err)
	}
	defer imageFile.Close()

	diskFile, err := w.OpenDisk()
	if err != nil {
		return nil, fmt.Errorf("failed to open disk: %w", err)
	}
	defer diskFile.Close()

	return w.writeBufferedWithStats(imageFile, diskFile, imageSize)
}

// writeBufferedWithStats writes data and returns statistics
func (w *Writer) writeBufferedWithStats(image, disk *os.File, size int64) (*WriteResult, error) {
	buffer := make([]byte, w.BlockSize)
	var written int64
	startTime := time.Now()

	if w.OnProgress != nil {
		w.OnProgress(0, size)
	}
	if w.OnStatus != nil {
		w.OnStatus(fmt.Sprintf("Writing %.2f MB...", float64(size)/(1024*1024)))
	}

	for {
		n, err := image.Read(buffer)
		if n == 0 {
			if err == io.EOF {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("read error: %w", err)
			}
		}

		if _, err := disk.Write(buffer[:n]); err != nil {
			return nil, fmt.Errorf("write error at offset %d: %w", written, err)
		}

		written += int64(n)

		if w.OnProgress != nil {
			w.OnProgress(written, size)
		}
	}

	if err := disk.Sync(); err != nil {
		return nil, fmt.Errorf("sync error: %w", err)
	}

	elapsed := time.Since(startTime)
	mbWritten := float64(written) / (1024 * 1024)
	mbPerSec := mbWritten / elapsed.Seconds()

	if w.OnStatus != nil {
		w.OnStatus(fmt.Sprintf("Write complete: %.1f MB in %.1f seconds (%.1f MB/s)",
			mbWritten, elapsed.Seconds(), mbPerSec))
	}

	return &WriteResult{
		BytesWritten: written,
		Duration:     elapsed,
		SpeedMBps:    mbPerSec,
	}, nil
}
