package filesystem

import "testing"

func TestGetDisks(t *testing.T) {
	disks, err := GetDisks()
	if err != nil {
		if err.Error() == "no available disks found" {
			t.Skip("No readable disks in this environment")
		}
		t.Fatalf("GetDisks failed: %v", err)
	}

	if len(disks) == 0 {
		t.Fatal("no disks found")
	}

	for _, d := range disks {
		t.Logf(
			"Device: %s | Mount: %s | Total: %d | Free: %d",
			d.Device,
			d.Mountpoint,
			d.Total,
			d.Free,
		)
	}
}
