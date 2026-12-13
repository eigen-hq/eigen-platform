package v1alpha1

// BandwidthOf is what the app sends out at most in Mbit/s (E-541): its
// own, else the cell's; never above ceiling where one is set, and 0 (no
// cap) only where the cell's is off and no ceiling holds.
func (s *AppSpec) BandwidthOf(cell, ceiling int32) int32 {
	b := s.Needs.Bandwidth
	if b <= 0 {
		b = cell
	}
	if ceiling > 0 && (b <= 0 || b > ceiling) {
		b = ceiling
	}
	return max(b, 0)
}
