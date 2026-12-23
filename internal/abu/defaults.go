package abu

// Default is the organization chroma abu use chose for an Abu.
type Default struct {
	Org string `json:"org"`
}

// settings are Abu's own, in <config>/chroma/abu.json.
type settings struct {
	Defaults map[string]Default `json:"defaults,omitempty"` // By Abu URL.
}

func (a *app) settings() (*settings, error) {
	if a.saved != nil {
		return a.saved, nil
	}
	var s settings
	if err := a.rt.LoadSettings(name, &s); err != nil {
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
	return a.rt.SaveSettings(name, s)
}
