package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/system_setting"
	"gopkg.in/yaml.v3"
)

type cubeConfig struct {
	Environment map[string]string `yaml:"environment"`
	SecretFiles map[string]string `yaml:"secret_files"`
	Defaults    struct {
		Address      string `yaml:"server_address"`
		Name         string `yaml:"system_name"`
		Registration *bool  `yaml:"password_registration"`
		RPM          *int   `yaml:"requests_per_minute"`
		OIDC         *struct {
			Display string `yaml:"display_name"`
			ID      string `yaml:"client_id"`
			File    string `yaml:"client_secret_file"`
			Base    string `yaml:"base_url"`
		} `yaml:"oidc"`
	} `yaml:"defaults"`
}

func readCubeSecret(file string) (string, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	value := strings.TrimRight(string(b), "\r\n")
	if value == "" || strings.ContainsAny(value, "\r\n\x00") {
		return "", errors.New("invalid Cube secret file")
	}
	return value, nil
}

// Called once before InitEnv. Existing environment (including .env) wins.
func loadCubeConfig(path string) error {
	optional := path == ""
	if optional {
		path = "config.yaml"
	}
	b, err := os.ReadFile(path)
	if optional && os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var cfg cubeConfig
	decoder := yaml.NewDecoder(bytes.NewReader(b))
	decoder.KnownFields(true)
	if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF {
		return errors.New("invalid Cube configuration; expected one YAML document")
	}
	if cfg.Environment == nil {
		cfg.Environment = map[string]string{}
	}
	for key, file := range cfg.SecretFiles {
		if _, exists := cfg.Environment[key]; exists {
			return fmt.Errorf("duplicate environment key: %s", key)
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		cfg.Environment[key], err = readCubeSecret(file)
		if err != nil {
			return err
		}
	}
	valid := regexp.MustCompile("^[A-Z][A-Z0-9_]*$")
	for key, v := range cfg.Environment {
		if !valid.MatchString(key) || strings.ContainsRune(v, 0) {
			return errors.New("invalid environment entry")
		}
		if key == "PORT" {
			n, e := strconv.Atoi(v)
			if e != nil || n < 1 || n > 65535 {
				return errors.New("invalid PORT")
			}
		}
	}
	d := cfg.Defaults
	if d.RPM != nil && *d.RPM <= 0 {
		return errors.New("requests_per_minute must be positive")
	}
	if d.Address != "" {
		u, e := url.Parse(d.Address)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" {
			return errors.New("invalid server_address")
		}
	}
	var oidc *system_setting.OIDCSettings
	if o := d.OIDC; o != nil {
		u, e := url.Parse(o.Base)
		if e != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || o.ID == "" {
			return errors.New("invalid Cube OIDC client or base URL")
		}
		secret, e := readCubeSecret(o.File)
		if e != nil {
			return e
		}
		base := strings.TrimRight(o.Base, "/")
		oidc = &system_setting.OIDCSettings{
			Enabled: true, DisplayName: o.Display, ClientId: o.ID, ClientSecret: secret,
			AuthorizationEndpoint: base + "/authorize/",
			TokenEndpoint:         base + "/token/",
			UserInfoEndpoint:      base + "/userinfo/",
		}
	}
	for key, v := range cfg.Environment {
		if _, exists := os.LookupEnv(key); !exists {
			if err = os.Setenv(key, v); err != nil {
				return err
			}
		}
	}
	if d.Address != "" {
		system_setting.ServerAddress = d.Address
	}
	if d.Name != "" {
		common.SystemName = d.Name
	}
	if d.Registration != nil {
		common.PasswordRegisterEnabled = *d.Registration
	}
	if d.RPM != nil {
		setting.ModelRequestRateLimitEnabled = true
		setting.ModelRequestRateLimitDurationMinutes = 1
		setting.ModelRequestRateLimitCount = *d.RPM
		setting.ModelRequestRateLimitSuccessCount = 0
	}
	if oidc != nil {
		*system_setting.GetOIDCSettings() = *oidc
	}
	return nil
}
