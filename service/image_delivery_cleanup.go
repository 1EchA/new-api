package service

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/system_setting"

	"github.com/bytedance/gopkg/util/gopool"
)

type imageAssetEntry struct {
	meta    *StoredImageAsset
	metaPath string
}

func StartImageAssetCleanupTask() {
	setting := system_setting.GetImageDeliverySetting()
	if !setting.CleanupEnabled {
		return
	}

	interval := time.Duration(setting.CleanupIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 30 * time.Minute
	}

	gopool.Go(func() {
		runImageAssetCleanup()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for range ticker.C {
			runImageAssetCleanup()
		}
	})
}

func runImageAssetCleanup() {
	setting := system_setting.GetImageDeliverySetting()
	if strings.TrimSpace(strings.ToLower(setting.StorageDriver)) != "local" {
		return
	}

	store := newLocalImageAssetStore(setting.LocalPath)
	entries, totalBytes, err := store.listAssets()
	if err != nil {
		common.SysError("image asset cleanup list failed: " + err.Error())
		return
	}

	removedCount := 0
	removedBytes := int64(0)
	now := time.Now()
	retentionCutoff := time.Time{}
	if setting.RetentionHours > 0 {
		retentionCutoff = now.Add(-time.Duration(setting.RetentionHours) * time.Hour)
	}

	kept := make([]imageAssetEntry, 0, len(entries))
	for _, entry := range entries {
		if !retentionCutoff.IsZero() && time.Unix(entry.meta.CreatedAt, 0).Before(retentionCutoff) {
			if size, removeErr := store.deleteAsset(entry); removeErr == nil {
				removedCount++
				removedBytes += size
				totalBytes -= size
				continue
			}
		}
		kept = append(kept, entry)
	}

	maxBytes := setting.MaxTotalBytes
	if maxBytes > 0 && totalBytes > maxBytes {
		sort.Slice(kept, func(i, j int) bool {
			return kept[i].meta.CreatedAt < kept[j].meta.CreatedAt
		})
		for _, entry := range kept {
			if totalBytes <= maxBytes {
				break
			}
			size, removeErr := store.deleteAsset(entry)
			if removeErr != nil {
				continue
			}
			removedCount++
			removedBytes += size
			totalBytes -= size
		}
	}

	if removedCount > 0 {
		common.SysLog("image asset cleanup removed " + common.Bytes2Size(removedBytes) + " across " + common.Interface2String(removedCount) + " files")
	}
}

func (s *localImageAssetStore) listAssets() ([]imageAssetEntry, int64, error) {
	if err := os.MkdirAll(s.baseDir, 0o755); err != nil {
		return nil, 0, err
	}

	pattern := filepath.Join(s.baseDir, "*.json")
	metaFiles, err := filepath.Glob(pattern)
	if err != nil {
		return nil, 0, err
	}

	entries := make([]imageAssetEntry, 0, len(metaFiles))
	totalBytes := int64(0)
	for _, metaPath := range metaFiles {
		metaBytes, readErr := os.ReadFile(metaPath)
		if readErr != nil {
			continue
		}
		var meta StoredImageAsset
		if err := common.Unmarshal(metaBytes, &meta); err != nil {
			continue
		}
		entries = append(entries, imageAssetEntry{
			meta:    &meta,
			metaPath: metaPath,
		})
		totalBytes += meta.ContentBytes
	}
	return entries, totalBytes, nil
}

func (s *localImageAssetStore) deleteAsset(entry imageAssetEntry) (int64, error) {
	size := entry.meta.ContentBytes
	if err := os.Remove(entry.meta.FilePath); err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	if err := os.Remove(entry.metaPath); err != nil && !os.IsNotExist(err) {
		return 0, err
	}
	return size, nil
}
