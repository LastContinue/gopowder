package nix

import (
	"fmt"
	"os"

	"github.com/BurntSushi/toml"
)

const fallbackConfigPath = "~/.config/gopowder/config.toml"

type Decoder interface {
	DecodeIntoFlakeSettings(string, *FlakeSettings) error
}

type RealFileDecoder struct {
	UserHomeDir func() (string, error)
	Stat        func(string) (os.FileInfo, error)
	DecodeFile  func(string, *FlakeSettings) (toml.MetaData, error)
}

func (d RealFileDecoder) DecodeIntoFlakeSettings(configFilePath string, fs *FlakeSettings) error {

	usingDefault := configFilePath == ""
	if usingDefault {
		configFilePath = fallbackConfigPath
	}

	file, err := expandTilde(configFilePath, d.UserHomeDir)
	if err != nil {
		return err
	}

	if _, err := d.Stat(file); err != nil {
		if usingDefault {
			return fmt.Errorf("no config file at %s: create one or pass --config: %w", file, err)
		}

		return fmt.Errorf("config file %s: %w", file, err)
	}

	_, err = d.DecodeFile(file, fs)

	return err
}
