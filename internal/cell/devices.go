package cell

const (
	// Devices is the ConfigMap with what the company set for people's
	// computers (E-623, E-790), and the Secret with the password of its
	// Wi-Fi for them.
	Devices = "cell-devices"
	// DevicesKey is the switch, "true" when computers may join and report;
	// DevicesSettings the rest.
	DevicesKey      = "on"
	DevicesSettings = "settings.json"
	// DevicesWiFi is the password's key in the Secret.
	DevicesWiFi = "wifi"
)
