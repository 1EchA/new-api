package common

import (
	"io"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDiskStorageNewReaderReturnsIndependentReaders(t *testing.T) {
	payload := []byte("replayable disk-backed request body")
	file, err := os.CreateTemp(t.TempDir(), "body-replay-*")
	require.NoError(t, err)
	_, err = file.Write(payload)
	require.NoError(t, err)
	_, err = file.Seek(0, io.SeekStart)
	require.NoError(t, err)
	t.Cleanup(func() { _ = file.Close() })

	storage := &diskStorage{file: file, filePath: file.Name(), size: int64(len(payload))}
	first, err := storage.NewReader()
	require.NoError(t, err)
	t.Cleanup(func() { _ = first.Close() })
	second, err := storage.NewReader()
	require.NoError(t, err)
	t.Cleanup(func() { _ = second.Close() })

	firstBytes, err := io.ReadAll(first)
	require.NoError(t, err)
	secondBytes, err := io.ReadAll(second)
	require.NoError(t, err)
	require.Equal(t, payload, firstBytes)
	require.Equal(t, payload, secondBytes)
}
