package cell

// BrowserMemory is what an open browser takes on a computer (E-1616). A heavy
// page takes a little more, which the machine has left before it stops pods.
const BrowserMemory int64 = 800 << 20

// MemoryLine is how much memory a machine of that size keeps free: below it,
// it stops pods after a minute (evictionSoft of kubelet_room in
// deploy/node.sh, 8 % of it).
func MemoryLine(size int64) int64 {
	return 2 * min(max(size/25, 256<<20), 1<<30)
}
