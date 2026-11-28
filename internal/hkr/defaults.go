package hkr

// Default is the organization chroma hkr use chose for an HKr.
type Default struct {
	Org string `json:"org"`
}

// settings are HKr's own, in <config>/chroma/hkr.json.
type settings struct {
	Defaults map[string]Default `json:"defaults,omitempty"` // By HKr URL.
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
