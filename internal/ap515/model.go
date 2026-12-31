// Package ap515 model types.
package ap515

// RadiusServer is a RADIUS server configuration.
type RadiusServer struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	AcctPort   int    `json:"acctPort"`
	Timeout    int    `json:"timeout"`
	RetryCount int    `json:"retryCount"`
}

// SSID is a wireless network profile configuration.
type SSID struct {
	Profile       string `json:"profile"`
	ESSID         string `json:"essid"`
	Enable        bool   `json:"enable"`
	Type          string `json:"type"` // "enterprise"|"encrypted"
	AuthServer    string `json:"authServer,omitempty"`
	PassphraseSet bool   `json:"passphraseSet,omitempty"`
	RFBand        string `json:"rfBand"`
	Dot11k        bool   `json:"dot11k"`
	Dot11v        bool   `json:"dot11v"`
	Dot11r        bool   `json:"dot11r"`
	MDID          int    `json:"mdid"`
}

// IsEnterprise reports whether the SSID uses enterprise authentication.
func (s SSID) IsEnterprise() bool {
	return s.Type == "enterprise"
}

// Radio is the radio configuration.
type Radio struct {
	GChannels       []int    `json:"gChannels,omitempty"`
	AChannels       []int    `json:"aChannels,omitempty"`
	WideBands       []string `json:"wideBands"`
	Support80MHz    bool     `json:"support80mhz"`
	Support160MHz   bool     `json:"support160mhz"`
	BandSteering    string   `json:"bandSteering"`
	AirTimeFairness string   `json:"airTimeFairness"`
	MinTxPower      int      `json:"minTxPower"`
	MaxTxPower      int      `json:"maxTxPower"`
	ClientAware     bool     `json:"clientAware"`
	Scanning        bool     `json:"scanning"`
}

// DesiredConfig is the desired device configuration.
type DesiredConfig struct {
	RadiusServer RadiusServer `json:"radiusServer"`
	SSIDs        []SSID       `json:"ssids"`
	Radio        Radio        `json:"radio"`
}

// Secrets holds sensitive credentials; never JSON-serialized to clients.
type Secrets struct {
	AdminPassword string
	RadiusSecret  string
	PSKs          map[int]string
}

// DefaultDesired returns the homelab mireo default configuration.
func DefaultDesired() DesiredConfig {
	return DesiredConfig{
		RadiusServer: RadiusServer{
			Name:       "nix2twink-radius",
			Host:       "10.8.0.37",
			Port:       1812,
			AcctPort:   1813,
			Timeout:    5,
			RetryCount: 3,
		},
		SSIDs: []SSID{
			{
				Profile:    "nix2twink",
				ESSID:      "nix2twink",
				Enable:     true,
				Type:       "enterprise",
				AuthServer: "nix2twink-radius",
				RFBand:     "all",
				Dot11k:     true,
				Dot11v:     true,
				Dot11r:     false,
				MDID:       1,
			},
			{
				Profile:       "AP-solut Vodka",
				ESSID:         "AP-solut Vodka",
				Enable:        true,
				Type:          "encrypted",
				PassphraseSet: false,
				RFBand:        "all",
				Dot11k:        true,
				Dot11v:        true,
				MDID:          1,
			},
		},
		Radio: Radio{
			GChannels:       nil,
			AChannels:       nil,
			WideBands:       []string{"5ghz"},
			Support80MHz:    true,
			Support160MHz:   false,
			BandSteering:    "prefer-higher-band",
			AirTimeFairness: "default-access",
			MinTxPower:      9,
			MaxTxPower:      127,
			ClientAware:     true,
			Scanning:        true,
		},
	}
}
