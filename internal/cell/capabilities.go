package cell

// Capabilities is the ConfigMap in SystemNamespace with what admins said an
// app is for (E-464), a key per app: it stays when a later version is read.
// It ships without data, so an update keeps it; only the API uses it.
const Capabilities = "cell-capabilities"
