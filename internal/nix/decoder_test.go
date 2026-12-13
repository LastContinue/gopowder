package nix

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
)

func TestRealFileDecoderUserHomeDir(t *testing.T) {

	fs := FlakeSettings{}

	decoderHomeError := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "", errors.New("home error")
		},
	}

	decoderStatError := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "config.toml", nil
		},
		Stat: func(_path string) (os.FileInfo, error) {
			return nil, errors.New("stat error")
		},
	}

	decoderDecodeFileError := RealFileDecoder{
		UserHomeDir: os.UserHomeDir,
		// The stat must succeed so the decode path is actually reached
		Stat: func(_ string) (os.FileInfo, error) {
			return nil, nil
		},
		DecodeFile: func(_file string, _fs *FlakeSettings) (toml.MetaData, error) {
			return toml.MetaData{}, errors.New("Decode File Error")
		},
	}

	decoderNoError := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "config.toml", nil
		},
		Stat: func(_path string) (os.FileInfo, error) {
			return nil, nil
		},
		DecodeFile: func(_file string, _fs *FlakeSettings) (toml.MetaData, error) {
			return toml.MetaData{}, nil
		},
	}

	tests := []struct {
		name    string
		decoder RealFileDecoder
		wantErr bool
	}{
		{
			name:    "Catches Home Dir Error",
			decoder: decoderHomeError,
			wantErr: true,
		},
		{
			name:    "Catches Stat Error",
			decoder: decoderStatError,
			wantErr: true,
		},
		{
			name:    "Catches Decode File Error",
			decoder: decoderDecodeFileError,
			wantErr: true,
		},
		{
			name:    "No Errors",
			decoder: decoderNoError,
			wantErr: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.decoder.DecodeIntoFlakeSettings("config.toml", &fs)

			if (err != nil) != tt.wantErr {
				t.Errorf("Expected %s", tt.name)
			}

			if (err != nil) && !tt.wantErr {
				t.Errorf("Expected %s to not return an error", tt.name)
			}
		})
	}
}

func TestRealFileDecoderExplicitPathDoesNotFallBack(t *testing.T) {
	var statPaths []string
	decodeCalled := false

	decoder := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "/home/tester", nil
		},
		Stat: func(path string) (os.FileInfo, error) {
			statPaths = append(statPaths, path)
			return nil, os.ErrNotExist
		},
		DecodeFile: func(_ string, _ *FlakeSettings) (toml.MetaData, error) {
			decodeCalled = true
			return toml.MetaData{}, nil
		},
	}

	err := decoder.DecodeIntoFlakeSettings("/nope/custom.toml", &FlakeSettings{})
	if err == nil {
		t.Fatal("expected an error for a missing explicit config")
	}

	if !strings.Contains(err.Error(), "/nope/custom.toml") {
		t.Errorf("expected the error to name the requested file, got %v", err)
	}

	if len(statPaths) != 1 || statPaths[0] != "/nope/custom.toml" {
		t.Errorf("expected only the requested path to be stat'd, got %v", statPaths)
	}

	if decodeCalled {
		t.Error("a missing explicit config must not fall through to the default")
	}
}

func TestRealFileDecoderUsesDefaultWhenPathIsEmpty(t *testing.T) {
	var statPath string

	decoder := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "/home/tester", nil
		},
		Stat: func(path string) (os.FileInfo, error) {
			statPath = path
			return nil, nil
		},
		DecodeFile: func(_ string, _ *FlakeSettings) (toml.MetaData, error) {
			return toml.MetaData{}, nil
		},
	}

	if err := decoder.DecodeIntoFlakeSettings("", &FlakeSettings{}); err != nil {
		t.Fatalf("DecodeIntoFlakeSettings() error = %v", err)
	}

	want := "/home/tester/.config/gopowder/config.toml"
	if statPath != want {
		t.Errorf("stat'd %q, want the default config %q", statPath, want)
	}
}

func TestRealFileDecoderMissingDefaultExplainsWhatToDo(t *testing.T) {
	decoder := RealFileDecoder{
		UserHomeDir: func() (string, error) {
			return "/home/tester", nil
		},
		Stat: func(_ string) (os.FileInfo, error) {
			return nil, os.ErrNotExist
		},
		DecodeFile: func(_ string, _ *FlakeSettings) (toml.MetaData, error) {
			return toml.MetaData{}, nil
		},
	}

	err := decoder.DecodeIntoFlakeSettings("", &FlakeSettings{})
	if err == nil {
		t.Fatal("expected an error for a missing default config")
	}

	for _, want := range []string{"/home/tester/.config/gopowder/config.toml", "--config"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to contain %q, got %v", want, err)
		}
	}
}
