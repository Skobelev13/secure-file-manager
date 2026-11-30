package filesystem

import (
	"fmt"

	"github.com/shirou/gopsutil/v4/disk"
)

// DiskInfo хранит информацию о диске.
type DiskInfo struct {
	Device      string
	Mountpoint  string
	FSType      string
	Total       uint64
	Free        uint64
	Used        uint64
	UsedPercent float64
}

// GetDisks получает информацию о доступных дисках.
func GetDisks() ([]DiskInfo, error) {
	partitions, err := disk.Partitions(false)
	if err != nil {
		return nil, fmt.Errorf("get partitions: %w", err)
	}

	disks := make([]DiskInfo, 0, len(partitions))

	for _, partition := range partitions {
		usage, err := disk.Usage(partition.Mountpoint)
		if err != nil {
			continue
		}

		disks = append(disks, DiskInfo{
			Device:      partition.Device,
			Mountpoint:  partition.Mountpoint,
			FSType:      partition.Fstype,
			Total:       usage.Total,
			Free:        usage.Free,
			Used:        usage.Used,
			UsedPercent: usage.UsedPercent,
		})
	}

	if len(disks) == 0 {
		return nil, fmt.Errorf("no available disks found")
	}

	return disks, nil
}
