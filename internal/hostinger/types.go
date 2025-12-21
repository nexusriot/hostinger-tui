package hostinger

type VM struct {
	ID       string
	Hostname string
	Status   string
	IP       string

	Raw map[string]any
}
