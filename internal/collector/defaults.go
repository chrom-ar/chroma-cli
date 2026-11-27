package collector

// Default is the organization and, optionally, project that chroma
// collector use chose for a Collector.
type Default struct {
	Org     string `json:"org"`
	Project string `json:"project,omitempty"`
}

// settings are Collector's own, in <config>/chroma/collector.json.
type settings struct {
	Defaults map[string]Default `json:"defaults,omitempty"` // By Collector URL.
}

func (a *app) settings() (*settings, error) {
	if a.saved != nil {
		return a.saved, nil
	}
	var s settings
	if err := a.rt.LoadSettings(product, &s); err != nil {
		return nil, err
	}
	a.saved = &s
	return a.saved, nil
}

func (a *app) saveSettings() error {
	s, err := a.settings()
	if err != nil {
		return err
	}
	return a.rt.SaveSettings(product, s)
}
