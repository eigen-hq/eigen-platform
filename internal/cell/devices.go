package cell

const (
	// Devices is the ConfigMap with what the company set for people's
	// computers (E-623, E-830), and the Secret with the password of its
	// Wi-Fi for them.
	Devices = "cell-devices"
	// DevicesKey is the switch, "false" when no computer may join or report,
	// on from the start (E-1671): nothing happens until someone adds theirs;
	// DevicesSettings the rest.
	DevicesKey      = "on"
	DevicesSettings = "settings.json"
	// DevicesWiFi is the password's key in the Secret.
	DevicesWiFi = "wifi"
	// DevicesWiFiID names that password: a new one has a new name.
	DevicesWiFiID = "wifi-id"
)
